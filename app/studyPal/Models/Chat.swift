import Foundation

/// A conversation in the chat list (`GET /api/chats`).
nonisolated struct ChatSummary: Codable, Hashable, Sendable, Identifiable {
    let id: Int
    let title: String
    /// Nil when the provider it used has been removed.
    let providerId: Int?
    let kind: ProviderKind
    /// Nil means the provider's default model.
    let model: String?
    let updatedAt: String
}

/// Response of `GET /api/chats/:id`.
nonisolated struct ChatDetail: Codable, Hashable, Sendable {
    let chat: ChatSummary
    let items: [ChatItem]
}

/// One row of a stored conversation, or of a live turn.
nonisolated enum ChatItem: Codable, Hashable, Sendable {
    case user(text: String)
    case assistant(text: String)
    case tool(ToolCall)
    /// A row of a kind this build does not know.
    case other

    private enum CodingKeys: String, CodingKey {
        case type, text, id, name, input, result, needsApproval
    }

    init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        switch try container.decode(String.self, forKey: .type) {
        case "user": self = .user(text: try container.decode(String.self, forKey: .text))
        case "assistant": self = .assistant(text: try container.decode(String.self, forKey: .text))
        case "tool": self = .tool(try ToolCall(from: decoder))
        default: self = .other
        }
    }

    func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        switch self {
        case .user(let text):
            try container.encode("user", forKey: .type)
            try container.encode(text, forKey: .text)
        case .assistant(let text):
            try container.encode("assistant", forKey: .type)
            try container.encode(text, forKey: .text)
        case .tool(let call):
            try container.encode("tool", forKey: .type)
            try container.encode(call.id, forKey: .id)
            try container.encode(call.name, forKey: .name)
            try container.encode(call.input, forKey: .input)
            try container.encodeIfPresent(call.result, forKey: .result)
            try container.encodeIfPresent(call.needsApproval, forKey: .needsApproval)
        case .other:
            try container.encode("other", forKey: .type)
        }
    }
}

/// A tool the assistant called, with its result once it has one.
nonisolated struct ToolCall: Codable, Hashable, Sendable {
    let id: String
    let name: String
    let input: JSONValue
    /// Absent while the call is still waiting for approval or running.
    let result: ToolResult?
    /// Only on live calls: the call waits for the user's approval.
    let needsApproval: Bool?

    init(id: String, name: String, input: JSONValue, result: ToolResult? = nil, needsApproval: Bool? = nil) {
        self.id = id
        self.name = name
        self.input = input
        self.result = result
        self.needsApproval = needsApproval
    }
}

nonisolated struct ToolResult: Codable, Hashable, Sendable {
    let ok: Bool
    let content: String
}

/// Body of `POST /api/chats`. Omit `model` to use the provider's default.
nonisolated struct NewChat: Encodable, Sendable {
    let providerId: Int
    let model: String?
}

/// Body of `PATCH /api/chats/:id`: the provider and model the chat uses from now on.
nonisolated struct ChatModelChange: Encodable, Sendable {
    let providerId: Int
    let model: String?
}

/// Body of `POST /api/chats/:id/messages`.
nonisolated struct ChatMessage: Encodable, Sendable {
    let text: String
}

/// Body of `POST /api/chat-approvals/:callId`.
nonisolated struct ChatApproval: Encodable, Sendable {
    let approve: Bool
}

/// Response of `POST /api/chats`.
nonisolated struct CreatedChat: Codable, Hashable, Sendable {
    let id: Int
}

/// Response of `PATCH /api/chats/:id`.
nonisolated struct UpdatedChat: Codable, Hashable, Sendable {
    let chat: ChatSummary
}

/// One event of the reply stream from `POST /api/chats/:id/messages`.
nonisolated enum ChatStreamEvent: Decodable, Sendable {
    case thinking
    case text(delta: String)
    case toolCall(ToolCall)
    case toolResult(id: String, ok: Bool, declined: Bool)
    /// The turn finished; `items` is the whole conversation as shown.
    case done(items: [ChatItem])
    case error(message: String)
    /// An event of a kind this build does not know.
    case other

    private enum CodingKeys: String, CodingKey {
        case type, delta, id, ok, declined, items, message
    }

    init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        switch try container.decode(String.self, forKey: .type) {
        case "thinking":
            self = .thinking
        case "text":
            self = .text(delta: try container.decode(String.self, forKey: .delta))
        case "tool_call":
            self = .toolCall(try ToolCall(from: decoder))
        case "tool_result":
            self = .toolResult(
                id: try container.decode(String.self, forKey: .id),
                ok: try container.decode(Bool.self, forKey: .ok),
                declined: try container.decodeIfPresent(Bool.self, forKey: .declined) ?? false)
        case "done":
            self = .done(items: try container.decode([ChatItem].self, forKey: .items))
        case "error":
            self = .error(message: try container.decode(String.self, forKey: .message))
        default:
            self = .other
        }
    }
}
