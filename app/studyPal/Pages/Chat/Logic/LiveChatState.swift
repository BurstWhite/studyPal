import Foundation

/// A tool call as the chat shows it: stored, or streamed while its turn runs.
nonisolated struct LiveTool: Hashable, Sendable {
    /// What the core sends with the result of a declined write.
    static let declinedMessage = "用户没有同意这次操作。"

    let id: String
    let name: String
    let input: JSONValue
    var result: ToolResult?
    /// Waiting for the user to approve or decline.
    var awaiting = false
    var declined = false

    init(id: String, name: String, input: JSONValue, result: ToolResult? = nil, awaiting: Bool = false) {
        self.id = id
        self.name = name
        self.input = input
        self.result = result
        self.awaiting = awaiting
    }

    init(call: ToolCall, awaiting: Bool = false) {
        self.init(id: call.id, name: call.name, input: call.input, result: call.result, awaiting: awaiting)
    }

    /// Declined by the user. After a reload only the stored result says so.
    var isDeclined: Bool {
        declined || result?.content == Self.declinedMessage
    }
}

/// One row of a conversation.
nonisolated enum LiveItem: Hashable, Sendable {
    case user(String)
    case assistant(String)
    case tool(LiveTool)

    /// A stored row as the chat shows it. Rows of an unknown kind are not shown.
    init?(stored: ChatItem) {
        switch stored {
        case .user(let text): self = .user(text)
        case .assistant(let text): self = .assistant(text)
        case .tool(let call): self = .tool(LiveTool(call: call))
        case .other: return nil
        }
    }
}

/// What a chat shows: its rows and the state of its turn.
nonisolated struct LiveChatState: Equatable, Sendable {
    var items: [LiveItem] = []
    var running = false
    var thinking = false
    var problem: String?
    /// The message of a failed turn, to put back in the input box.
    var returnedDraft: String?

    /// Appends streamed text to the reply being written, or starts one.
    /// The reply's string is taken out of the row first, so appending does not copy it.
    mutating func appendText(_ delta: String) {
        thinking = false
        if let last = items.indices.last, case .assistant(var text) = items[last] {
            items[last] = .assistant("")
            text += delta
            items[last] = .assistant(text)
        } else {
            items.append(.assistant(delta))
        }
    }

    /// Sets the approval state of every call with the id.
    mutating func updateTool(_ id: String, _ change: (inout LiveTool) -> Void) {
        for index in items.indices {
            guard case .tool(var tool) = items[index], tool.id == id else { continue }
            change(&tool)
            items[index] = .tool(tool)
        }
    }
}
