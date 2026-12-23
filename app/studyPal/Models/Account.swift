import Foundation

/// The ZJU account and its last syncs, from `GET /api/zju/account`.
nonisolated struct AccountStatus: Codable, Hashable, Sendable {
    /// Nil when no account is saved.
    let username: String?
    let lastSync: LastSync

    nonisolated struct LastSync: Codable, Hashable, Sendable {
        let timetable: SyncLogEntry?
        let exams: SyncLogEntry?
        let assignments: SyncLogEntry?
    }
}

nonisolated struct SyncLogEntry: Codable, Hashable, Sendable {
    let ok: Bool
    let message: String?
    let itemCount: Int?
    /// SQLite's `datetime('now')` text, in UTC: `YYYY-MM-DD HH:MM:SS`.
    let finishedAt: String
}

/// Body of `PUT /api/zju/account`. The core signs in with it before saving.
nonisolated struct ZJUCredentials: Encodable, Sendable {
    let username: String
    let password: String
}

/// Body of `POST /api/zju/sync`.
nonisolated struct SyncRequest: Encodable, Sendable {
    /// The answer to the captcha the last sync asked for, if any.
    var captcha: String?
}

/// Response of `POST /api/zju/sync`.
nonisolated struct SyncResult: Codable, Hashable, Sendable {
    let timetable: PartResult
    let exams: PartResult
    let assignments: PartResult
    /// Set when the timetable needs a captcha answer to continue.
    let captcha: Captcha?

    nonisolated struct PartResult: Codable, Hashable, Sendable {
        let ok: Bool
        /// Number of items stored, when ok.
        let count: Int?
        let message: String?
    }

    nonisolated struct Captcha: Codable, Hashable, Sendable {
        let imageDataUrl: String
    }
}
