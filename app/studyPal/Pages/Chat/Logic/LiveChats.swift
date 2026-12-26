import Foundation
import Observation

/// What each chat shows, kept outside the chat page. A turn streams into here
/// while the user looks at another chat or page, so coming back shows it where it
/// is and its approval cards can still be answered. The core stores a turn only
/// once it has finished, so before then this is the only place its progress exists.
@MainActor
@Observable
final class LiveChats {
    private(set) var states: [Int: LiveChatState] = [:]
    @ObservationIgnored private var turns: [Int: Task<Void, Never>] = [:]
    @ObservationIgnored private let service: any ChatService

    /// Called when a turn ends, and when a tool has run: tools may have changed the schedule.
    @ObservationIgnored var scheduleChanged: () -> Void = {}

    init(service: any ChatService) {
        self.service = service
    }

    /// The chat's state; an idle, empty one until the chat has been shown or used.
    func state(of chatId: Int) -> LiveChatState {
        states[chatId] ?? LiveChatState()
    }

    /// Whether a turn is in progress in the chat.
    func isRunning(_ chatId: Int) -> Bool {
        states[chatId]?.running == true
    }

    /// Ids of the chats with a turn in progress.
    var runningChatIDs: Set<Int> {
        Set(states.compactMap { $0.value.running ? $0.key : nil })
    }

    /// Shows what the core has stored for a chat seen for the first time. After that
    /// the state is ahead of the core (a turn in progress, or one that just ended),
    /// so a later load must not overwrite it.
    func showStored(_ chatId: Int, items: [ChatItem]) {
        guard states[chatId] == nil else { return }
        states[chatId] = LiveChatState(items: items.compactMap(LiveItem.init(stored:)))
    }

    func setProblem(_ chatId: Int, _ problem: String?) {
        mutate(chatId) { $0.problem = problem }
    }

    func takeReturnedDraft(_ chatId: Int) {
        mutate(chatId) { $0.returnedDraft = nil }
    }

    /// Drops a deleted chat, whose id the core may later give to a new one.
    func forget(_ chatId: Int) {
        states[chatId] = nil
        turns[chatId] = nil
    }

    /// Sends a message and streams the turn into the chat's state. The turn runs on
    /// its own task, so it carries on when the page that sent it is gone.
    func send(_ text: String, to chatId: Int) {
        guard !isRunning(chatId) else { return }
        if states[chatId] == nil { states[chatId] = LiveChatState() }
        let before = state(of: chatId).items
        mutate(chatId) { state in
            state.items.append(.user(text))
            state.running = true
            state.thinking = false
            state.problem = nil
        }
        // The core's stream is opened here, not in the task, so the turn is under way before this returns.
        let events = service.send(text, to: chatId)
        turns[chatId] = Task { await runTurn(chatId, text: text, before: before, events: events) }
    }

    /// Stops a running turn. Its message goes back into the input box, as for a
    /// failed turn, but no error is shown: the user asked for it.
    func stop(_ chatId: Int) {
        turns[chatId]?.cancel()
    }

    /// The user's answer to one write the assistant wants to make.
    func decide(_ chatId: Int, callId: String, approve: Bool) {
        mutate(chatId) { state in
            state.updateTool(callId) { tool in tool.awaiting = false }
        }
        Task {
            do {
                try await service.answer(callId: callId, approve: approve)
            } catch {
                setProblem(chatId, error.localizedDescription)
            }
        }
    }

    /// One answer for a whole batch of writes.
    func decideAll(_ chatId: Int, callIds: [String], approve: Bool) {
        for callId in callIds {
            decide(chatId, callId: callId, approve: approve)
        }
    }

    /// Changes the state of a chat that is shown. A chat that was forgotten stays forgotten.
    private func mutate(_ chatId: Int, _ change: (inout LiveChatState) -> Void) {
        guard var state = states.removeValue(forKey: chatId) else { return }
        change(&state)
        states[chatId] = state
    }

    private func runTurn(
        _ chatId: Int,
        text: String,
        before: [LiveItem],
        events: AsyncThrowingStream<ChatStreamEvent, any Error>
    ) async {
        var finished = false
        // A failed turn is not stored, so its message goes back for another try.
        let fail = { (problem: String?) in
            self.mutate(chatId) { state in
                state.items = before
                state.problem = problem
                state.returnedDraft = text
            }
        }
        do {
            for try await event in events {
                switch event {
                case .thinking:
                    mutate(chatId) { $0.thinking = true }
                case .text(let delta):
                    mutate(chatId) { $0.appendText(delta) }
                case .toolCall(let call):
                    mutate(chatId) { state in
                        state.thinking = false
                        state.items.append(.tool(LiveTool(call: call, awaiting: call.needsApproval == true)))
                    }
                case .toolResult(let id, let ok, let declined):
                    mutate(chatId) { state in
                        state.updateTool(id) {
                            $0.awaiting = false
                            $0.declined = declined
                            $0.result = ToolResult(ok: ok, content: "")
                        }
                    }
                    scheduleChanged()
                case .done(let items):
                    finished = true
                    mutate(chatId) { $0.items = items.compactMap(LiveItem.init(stored:)) }
                case .error(let message):
                    finished = true
                    fail(message)
                case .other:
                    break
                }
            }
        } catch let error as CoreError where error.status != nil {
            // The core refused the message; its message says why.
            finished = true
            fail(error.localizedDescription)
        } catch {
            // Lost connection, or a stop, which ends the stream with a cancellation.
        }

        if !finished {
            fail(Task.isCancelled ? nil : Self.connectionLost)
        }
        mutate(chatId) { $0.running = false; $0.thinking = false }
        turns[chatId] = nil
        scheduleChanged()
    }

    private static let connectionLost = "连接中断了，这条消息没有处理完，请重试。"
}
