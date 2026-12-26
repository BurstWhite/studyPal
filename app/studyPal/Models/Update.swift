import Foundation

/// A newer release, from `GET /api/update`. The response is `null` when the app is up to date.
nonisolated struct UpdateInfo: Codable, Hashable, Sendable {
    let version: String
    let notes: String?
    /// The version running now.
    let current: String
}
