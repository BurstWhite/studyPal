import Foundation

/// One row of a conversation: a single item, or pending calls folded into a batch.
nonisolated enum ChatEntry: Identifiable, Sendable {
    /// A single row, with its index in the conversation.
    case item(LiveItem, index: Int)
    /// Two or more pending calls to the same tool, answered at once; `start` is the index of the first.
    case batch([LiveTool], start: Int)

    /// The index where the row starts, which is unique and stays put while a batch grows.
    var id: Int {
        switch self {
        case .item(_, let index): index
        case .batch(_, let start): start
        }
    }
}

/// Folds runs of two or more pending calls to the same tool, such as five "添加日程"
/// cards in a row, into one batch. Everything else stays as it is.
nonisolated enum ToolBatches {
    static func group(_ items: [LiveItem]) -> [ChatEntry] {
        var entries: [ChatEntry] = []
        var index = 0
        while index < items.count {
            guard case .tool(let first) = items[index], first.awaiting else {
                entries.append(.item(items[index], index: index))
                index += 1
                continue
            }
            var tools = [first]
            var next = index + 1
            while next < items.count, case .tool(let tool) = items[next], tool.awaiting, tool.name == first.name {
                tools.append(tool)
                next += 1
            }
            if tools.count == 1 {
                entries.append(.item(items[index], index: index))
            } else {
                entries.append(.batch(tools, start: index))
            }
            index = next
        }
        return entries
    }
}
