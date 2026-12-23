import Foundation
import Testing
@testable import studyPal

/// Stands in for the core: each turn's events are released by the test.
@MainActor
final class ScriptedChatService: ChatService {
    private var turns: [Int: AsyncThrowingStream<ChatStreamEvent, any Error>.Continuation] = [:]
    private(set) var answers: [(callId: String, approve: Bool)] = []
    var answerError: (any Error)?

    func send(_ text: String, to chatId: Int) -> AsyncThrowingStream<ChatStreamEvent, any Error> {
        AsyncThrowingStream { continuation in
            turns[chatId] = continuation
        }
    }

    func answer(callId: String, approve: Bool) async throws {
        if let answerError { throw answerError }
        answers.append((callId, approve))
    }

    func emit(_ chatId: Int, _ event: ChatStreamEvent) {
        turns[chatId]?.yield(event)
    }

    func end(_ chatId: Int) {
        turns[chatId]?.finish()
    }

    func breakOff(_ chatId: Int, _ error: any Error) {
        turns[chatId]?.finish(throwing: error)
    }
}

/// Lets queued work on the main actor run.
@MainActor
private func settle() async {
    for _ in 0..<20 {
        try? await Task.sleep(for: .milliseconds(2))
    }
}

@MainActor
struct LiveChatsTests {
    @Test func turnKeepsItsProgressWhileItsChatIsNotOnScreen() async {
        let service = ScriptedChatService()
        var scheduleChanges = 0
        let chats = LiveChats(service: service)
        chats.scheduleChanged = { scheduleChanges += 1 }

        chats.send("你好", to: 101)
        #expect(chats.state(of: 101).running)
        #expect(chats.state(of: 101).items == [.user("你好")])

        service.emit(101, .text(delta: "在"))
        await settle()
        // Coming back to the chat loads what the core has stored, which does not
        // include the turn yet; that must not wipe what is on screen.
        chats.showStored(101, items: [])
        #expect(chats.state(of: 101).items == [.user("你好"), .assistant("在")])

        service.emit(101, .done(items: [.user(text: "你好"), .assistant(text: "在的")]))
        service.end(101)
        await settle()
        #expect(!chats.state(of: 101).running)
        #expect(chats.state(of: 101).items == [.user("你好"), .assistant("在的")])
        #expect(scheduleChanges == 1)

        // A load that started before the turn ended cannot roll it back either.
        chats.showStored(101, items: [])
        #expect(chats.state(of: 101).items == [.user("你好"), .assistant("在的")])
        chats.forget(101)
    }

    @Test func failedTurnHandsItsMessageBackEvenIfTheChatWasClosed() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.showStored(102, items: [.user(text: "早")])

        chats.send("再试一次", to: 102)
        service.emit(102, .error(message: "API key 无效"))
        service.end(102)
        await settle()
        let state = chats.state(of: 102)
        #expect(!state.running)
        #expect(state.problem == "API key 无效")
        #expect(state.returnedDraft == "再试一次")
        #expect(state.items == [.user("早")])
        chats.forget(102)
    }

    @Test func theFirstLoadOfAChatIsShownUntilItIsForgotten() {
        let chats = LiveChats(service: ScriptedChatService())
        chats.showStored(103, items: [.user(text: "hi")])
        #expect(chats.state(of: 103).items == [.user("hi")])
        chats.forget(103)
        #expect(!chats.states.keys.contains(103))
        #expect(chats.state(of: 103) == LiveChatState())
    }

    @Test func aRefusedMessageShowsTheCoresWordsAndGivesBackTheDraft() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.send("你好", to: 104)
        service.breakOff(104, CoreError.http(status: 409, message: "上一条消息还在处理中"))
        await settle()
        #expect(chats.state(of: 104).problem == "上一条消息还在处理中")
        #expect(chats.state(of: 104).returnedDraft == "你好")
        #expect(chats.state(of: 104).items.isEmpty)
    }

    @Test func aLostConnectionSaysSoAndGivesBackTheDraft() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.send("你好", to: 105)
        service.end(105)
        await settle()
        #expect(chats.state(of: 105).problem == "连接中断了，这条消息没有处理完，请重试。")
        #expect(chats.state(of: 105).returnedDraft == "你好")
    }

    @Test func stoppingATurnGivesBackTheDraftWithoutAnError() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.showStored(106, items: [.user(text: "先前")])
        chats.send("写长一点", to: 106)
        service.emit(106, .text(delta: "好的，我开始写"))
        await settle()

        chats.stop(106)
        await settle()
        let state = chats.state(of: 106)
        #expect(!state.running)
        #expect(state.problem == nil)
        #expect(state.returnedDraft == "写长一点")
        #expect(state.items == [.user("先前")])
        chats.forget(106)
    }

    @Test func aSecondMessageWaitsForTheFirstTurn() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.send("一", to: 107)
        chats.send("二", to: 107)
        #expect(chats.state(of: 107).items == [.user("一")])
        #expect(chats.runningChatIDs == [107])
        service.end(107)
        await settle()
        #expect(chats.runningChatIDs.isEmpty)
    }

    @Test func pendingWritesWaitForTheUserAndAnswersGoToTheCore() async {
        let service = ScriptedChatService()
        var scheduleChanges = 0
        let chats = LiveChats(service: service)
        chats.scheduleChanged = { scheduleChanges += 1 }
        chats.send("排一下", to: 108)
        service.emit(108, .toolCall(ToolCall(id: "a", name: "create_event", input: .object([:]), needsApproval: true)))
        await settle()
        #expect(chats.state(of: 108).items.contains(.tool(LiveTool(id: "a", name: "create_event", input: .object([:]), awaiting: true))))

        chats.decide(108, callId: "a", approve: true)
        await settle()
        #expect(service.answers.count == 1)
        #expect(service.answers.first?.callId == "a")
        #expect(service.answers.first?.approve == true)
        #expect(chats.state(of: 108).items.contains { item in
            if case .tool(let tool) = item { return tool.id == "a" && !tool.awaiting }
            return false
        })

        service.emit(108, .toolResult(id: "a", ok: true, declined: false))
        await settle()
        #expect(scheduleChanges == 1)
        chats.forget(108)
    }

    @Test func aBatchIsAnsweredWithOneDecisionForEachCall() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.send("日程", to: 109)
        for id in ["a", "b"] {
            service.emit(109, .toolCall(ToolCall(id: id, name: "create_event", input: .object([:]), needsApproval: true)))
        }
        await settle()
        chats.decideAll(109, callIds: ["a", "b"], approve: false)
        await settle()
        #expect(service.answers.map(\.callId) == ["a", "b"])
        #expect(service.answers.allSatisfy { !$0.approve })
        chats.forget(109)
    }

    @Test func aDeclinedWriteIsRecognisedWhenItsResultArrives() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.send("删", to: 110)
        service.emit(110, .toolCall(ToolCall(id: "d", name: "delete_study_block", input: .object([:]), needsApproval: true)))
        service.emit(110, .toolResult(id: "d", ok: false, declined: true))
        await settle()
        let declined = chats.state(of: 110).items.compactMap { item -> LiveTool? in
            if case .tool(let tool) = item { return tool }
            return nil
        }.first
        #expect(declined?.isDeclined == true)
        #expect(declined?.awaiting == false)
        chats.forget(110)
    }

    @Test func aFailedAnswerShowsItsMessage() async {
        let service = ScriptedChatService()
        service.answerError = CoreError.http(status: 404, message: "这次操作已经不在等待确认")
        let chats = LiveChats(service: service)
        chats.showStored(111, items: [])
        chats.decide(111, callId: "x", approve: true)
        await settle()
        #expect(chats.state(of: 111).problem == "这次操作已经不在等待确认")
        chats.forget(111)
    }

    @Test func aForgottenChatIsNotBroughtBackByItsTurn() async {
        let service = ScriptedChatService()
        let chats = LiveChats(service: service)
        chats.send("再见", to: 112)
        chats.forget(112)
        service.emit(112, .text(delta: "好"))
        service.end(112)
        await settle()
        #expect(!chats.states.keys.contains(112))
    }
}
