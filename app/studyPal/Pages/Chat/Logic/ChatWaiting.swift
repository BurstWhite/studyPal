import Foundation

/// Whether the assistant is working but has nothing on screen yet: right after a
/// message is sent, after tool results go back, or while it is thinking.
nonisolated enum ChatWaiting {
    static func isWaitingForReply(items: [LiveItem], running: Bool, thinking: Bool) -> Bool {
        guard running else { return false }
        // A card waiting for the user's decision means the wait is on the user.
        let awaitingDecision = items.contains { item in
            if case .tool(let tool) = item { return tool.awaiting }
            return false
        }
        if awaitingDecision { return false }
        if thinking { return true }
        switch items.last {
        case nil, .user?:
            return true
        case .tool(let tool)?:
            // A finished call means the results are with the model now. A running
            // call shows its own spinner, and streaming text speaks for itself.
            return tool.result != nil
        case .assistant?:
            return false
        }
    }
}
