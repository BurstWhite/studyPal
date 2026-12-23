import Foundation

/// The core calls a chat turn needs. The app uses `CoreChatService`; tests script their own.
@MainActor
protocol ChatService {
    /// Sends a message and yields the turn's events as they come. Ending the
    /// consumer early stops the turn in the core.
    func send(_ text: String, to chatId: Int) -> AsyncThrowingStream<ChatStreamEvent, any Error>

    /// The user's answer to a write the assistant waits to make.
    func answer(callId: String, approve: Bool) async throws
}

/// The chat calls made through the core's HTTP API.
@MainActor
struct CoreChatService: ChatService {
    let core: CoreClient

    init(core: CoreClient = CoreClient()) {
        self.core = core
    }

    func send(_ text: String, to chatId: Int) -> AsyncThrowingStream<ChatStreamEvent, any Error> {
        AsyncThrowingStream { continuation in
            let task = Task {
                do {
                    let data = try core.stream("/api/chats/\(chatId)/messages", body: ChatMessage(text: text))
                    for try await event in data {
                        continuation.yield(try JSONDecoder().decode(ChatStreamEvent.self, from: event))
                    }
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            // The turn belongs to the chat, not to the page: it runs until it ends or is stopped.
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    func answer(callId: String, approve: Bool) async throws {
        let escaped = callId.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? callId
        let _: Acknowledgement = try await core.post("/api/chat-approvals/\(escaped)", body: ChatApproval(approve: approve))
    }
}
