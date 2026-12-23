import Foundation

/// Response of `GET /api/usage`: token use recorded from Claude Code and Codex
/// session logs on this Mac.
nonisolated struct UsageReport: Codable, Hashable, Sendable {
    let claude: ClaudeUsage
    let codex: CodexUsage
}

nonisolated struct ClaudeUsage: Codable, Hashable, Sendable {
    /// False when Claude Code has left no logs on this machine.
    let found: Bool
    let tokens: TokenWindows
    /// Nil until the status line bridge is enabled and has captured data.
    let limits: Limits?
    let bridge: BridgeStatus
}

nonisolated struct CodexUsage: Codable, Hashable, Sendable {
    let found: Bool
    let tokens: TokenWindows
    let limits: Limits?
}

nonisolated struct TokenWindows: Codable, Hashable, Sendable {
    let last5h: Totals
    let today: Totals
    let last7d: Totals
}

nonisolated struct Totals: Codable, Hashable, Sendable {
    /// Model requests counted.
    let requests: Int
    /// Uncached input, cache writes, cache reads and output, in tokens.
    let input: Int
    let cacheWrite: Int
    let cacheRead: Int
    let output: Int
    let total: Int
}

nonisolated struct Limits: Codable, Hashable, Sendable {
    let fiveHour: LimitWindow?
    let sevenDay: LimitWindow?
    /// ISO 8601 instant at which these figures were recorded.
    let capturedAt: String
}

nonisolated struct LimitWindow: Codable, Hashable, Sendable {
    /// 0 to 100, or above when over the limit.
    let usedPercent: Double
    /// ISO 8601 instant at which the window resets.
    let resetsAt: String
}

nonisolated struct BridgeStatus: Codable, Hashable, Sendable {
    let installed: Bool
    let settingsPath: String
    /// The status line command currently configured, if any.
    let currentCommand: String?
}

/// Response of `GET /api/usage/claude-bridge/preview`: what enabling the bridge would change.
nonisolated struct BridgePreview: Codable, Hashable, Sendable {
    let settingsPath: String
    let scriptPath: String
    let capturePath: String
    /// The `statusLine` setting before and after, as JSON text.
    let before: String
    let after: String
    let scriptContent: String
}

/// Body of `POST /api/usage/claude-bridge`. Enabling edits Claude Code's settings, so `consent` must be true.
nonisolated struct BridgeConsent: Encodable, Sendable {
    let consent: Bool
}

/// Response of `POST /api/usage/claude-bridge`.
nonisolated struct BridgeInstall: Codable, Hashable, Sendable {
    /// Where the previous settings were backed up, if there were any.
    let backup: String?
}
