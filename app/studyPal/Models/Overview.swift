import Foundation

/// Response of `GET /api/health`.
nonisolated struct Health: Codable, Hashable, Sendable {
    let ok: Bool
    let app: String
    /// ISO 8601 instant at which this build was made.
    let builtAt: String
    let version: String
}

/// Response of `GET /api/overview`.
nonisolated struct Overview: Codable, Hashable, Sendable {
    let events: Int
    let openAssignments: Int
    let studyBlocks: Int
    let studyBlocksDone: Int
    let providers: Int
}
