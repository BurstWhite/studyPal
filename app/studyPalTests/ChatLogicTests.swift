import Foundation
import Testing
@testable import studyPal

struct ChatLogicTests {
    private let user = LiveItem.user("帮我排一下")
    private let text = LiveItem.assistant("我来")

    private func tool(_ id: String, _ name: String = "list_events", awaiting: Bool = false, answered: Bool = false) -> LiveItem {
        .tool(LiveTool(
            id: id, name: name, input: .object([:]),
            result: answered ? ToolResult(ok: true, content: "") : nil,
            awaiting: awaiting
        ))
    }

    // MARK: Batches

    @Test func pendingCallsOfOneToolFoldIntoABatch() {
        let entries = ToolBatches.group([
            user,
            tool("a", "create_event", awaiting: true),
            tool("b", "create_event", awaiting: true),
            tool("c", "create_event", awaiting: true),
        ])
        #expect(entries.count == 2)
        guard case .batch(let tools, let start) = entries[1] else {
            Issue.record("expected a batch")
            return
        }
        #expect(start == 1)
        #expect(tools.map(\.id) == ["a", "b", "c"])
    }

    @Test func aSingleCallOtherToolsAndAnsweredCallsStayApart() {
        let entries = ToolBatches.group([
            tool("a", "create_event", awaiting: true),
            tool("b", "set_reminders", awaiting: true),
            tool("c", "set_reminders"),
            tool("d", "set_reminders", awaiting: true),
        ])
        #expect(entries.count == 4)
        #expect(entries.allSatisfy { entry in
            if case .item = entry { return true }
            return false
        })
        #expect(entries.map(\.id) == [0, 1, 2, 3])
    }

    // MARK: Waiting

    @Test func dotsShowFromSendingUntilTheFirstWordsArrive() {
        #expect(ChatWaiting.isWaitingForReply(items: [user], running: true, thinking: false))
        #expect(!ChatWaiting.isWaitingForReply(items: [user, text], running: true, thinking: false))
    }

    @Test func dotsReturnWhileTheModelReadsToolResults() {
        #expect(!ChatWaiting.isWaitingForReply(items: [user, tool("t")], running: true, thinking: false))
        #expect(ChatWaiting.isWaitingForReply(items: [user, tool("t", answered: true)], running: true, thinking: false))
        #expect(!ChatWaiting.isWaitingForReply(items: [user, tool("t", answered: true), text], running: true, thinking: false))
    }

    @Test func dotsShowWhileTheModelIsThinkingEvenAfterSomeText() {
        #expect(ChatWaiting.isWaitingForReply(items: [user, text], running: true, thinking: true))
    }

    @Test func noDotsWhileTheUserHasToApproveSomethingOrWhenIdle() {
        #expect(!ChatWaiting.isWaitingForReply(items: [user, tool("t", awaiting: true)], running: true, thinking: true))
        #expect(!ChatWaiting.isWaitingForReply(items: [user], running: false, thinking: false))
        #expect(!ChatWaiting.isWaitingForReply(items: [user, tool("t", answered: true)], running: false, thinking: false))
    }

    // MARK: Models

    private let providers = [
        Provider(id: 1, name: "DeepSeek", kind: .deepseek, baseUrl: "", model: "deepseek-chat", isDefault: true),
        Provider(id: 2, name: "Claude", kind: .anthropic, baseUrl: "", model: "", isDefault: false),
    ]

    @Test func oneWireFormatCanReplayAnotherOnlyWithinItsFamily() {
        #expect(ChatModels.sameWireFormat(.deepseek, .openAICompatible))
        #expect(ChatModels.sameWireFormat(.anthropic, .anthropic))
        #expect(!ChatModels.sameWireFormat(.anthropic, .opencode))
        #expect(!ChatModels.sameWireFormat(nil, .opencode))
    }

    @Test func aChatUsesItsOwnModelElseTheProvidersDefault() throws {
        let own = ChatSummary(id: 1, title: "", providerId: 1, kind: .deepseek, model: "deepseek-reasoner", updatedAt: "")
        let inherited = ChatSummary(id: 2, title: "", providerId: 1, kind: .deepseek, model: nil, updatedAt: "")
        let removed = ChatSummary(id: 3, title: "", providerId: nil, kind: .deepseek, model: nil, updatedAt: "")
        #expect(ChatModels.currentModel(of: own, providers: providers) == "deepseek-reasoner")
        #expect(ChatModels.currentModel(of: inherited, providers: providers) == "deepseek-chat")
        #expect(ChatModels.currentChoice(of: removed, providers: providers) == nil)
        #expect(ChatModels.currentChoice(of: inherited, providers: providers) == ModelChoice(providerId: 1, model: "deepseek-chat"))
    }

    @Test func theChosenAndConfiguredModelsAreAlwaysOffered() {
        let lists = [ModelList(providerId: 1, models: ["deepseek-chat", "deepseek-coder"], error: nil)]
        let options = ChatModels.options(
            providers: providers,
            lists: lists,
            value: ModelChoice(providerId: 1, model: "deepseek-reasoner")
        )
        #expect(options[0].models == ["deepseek-reasoner", "deepseek-chat", "deepseek-coder"])
        #expect(options[0].error == nil)
        // Without a list the configured model is still offered; a failed list says so.
        let failed = ChatModels.options(providers: providers, lists: [
            ModelList(providerId: 2, models: [], error: "连接超时"),
        ], value: nil)
        #expect(failed[1].models == [])
        #expect(failed[1].error == "连接超时")
        #expect(failed[0].models == ["deepseek-chat"])
    }

    @Test func newChatsStartOnTheDefaultOrOnTheChatInView() {
        #expect(ChatModels.defaultChoice(providers: providers) == ModelChoice(providerId: 1, model: "deepseek-chat"))
        let active = ChatSummary(id: 9, title: "", providerId: 2, kind: .anthropic, model: "claude-x", updatedAt: "")
        #expect(ChatModels.nextChoice(active: active, providers: providers) == ModelChoice(providerId: 2, model: "claude-x"))
        let orphan = ChatSummary(id: 8, title: "", providerId: nil, kind: .anthropic, model: nil, updatedAt: "")
        #expect(ChatModels.nextChoice(active: orphan, providers: providers) == ModelChoice(providerId: 1, model: "deepseek-chat"))
        #expect(ChatModels.defaultChoice(providers: []) == nil)
    }

    @Test func aModelChangeAsksOnlyWhenThereIsAConversation() {
        let deepseek = ModelChoice(providerId: 1, model: "deepseek-reasoner")
        let current = ModelChoice(providerId: 1, model: "deepseek-chat")
        #expect(ModelSwitch.plan(choice: current, current: current, chatKind: .deepseek, targetKind: .deepseek, hasMessages: true) == .unchanged)
        #expect(ModelSwitch.plan(choice: deepseek, current: current, chatKind: .deepseek, targetKind: .deepseek, hasMessages: false) == .apply)
        #expect(ModelSwitch.plan(choice: deepseek, current: current, chatKind: .deepseek, targetKind: .deepseek, hasMessages: true) == .ask(canKeep: true))
        let claude = ModelChoice(providerId: 2, model: "claude-x")
        #expect(ModelSwitch.plan(choice: claude, current: current, chatKind: .deepseek, targetKind: .anthropic, hasMessages: true) == .ask(canKeep: false))
    }

    // MARK: Chat list

    @Test func chatsSayTodayAndYesterdayByTheBeijingDay() {
        let now = Dates.parse("2026-12-23T00:30:00+08:00")!
        // The core stores UTC: 16:10 the day before is 00:10 in Beijing.
        #expect(ChatRow.updatedLabel("2026-12-22 16:10:00", now: now) == "今天 00:10")
        #expect(ChatRow.updatedLabel("2026-12-22 15:50:00", now: now) == "昨天 23:50")
        #expect(ChatRow.updatedLabel("2026-12-21 15:50:00", now: now) == "12/21 23:50")
        #expect(ChatRow.updatedLabel("", now: now) == "")
    }
}
