import Foundation

/// One occurrence of an event from `GET /api/events`. A repeating event yields
/// one entry per occurrence, so identify entries with `occurrenceID`.
nonisolated struct CalendarEntry: Codable, Hashable, Sendable {
    /// The event's id; shared by all occurrences of a repeating event.
    let id: Int
    /// `manual` for events the user made; otherwise the course, exam or sync source.
    let source: String
    let title: String
    let location: String?
    let notes: String?
    /// ISO 8601 instants of this occurrence.
    let start: String
    let end: String
    let allDay: Bool
    let series: Series

    nonisolated struct Series: Codable, Hashable, Sendable {
        let startsAt: String
        let endsAt: String
        let rrule: String?
    }

    var isManual: Bool { source == "manual" }
    var occurrenceID: String { "\(id)@\(start)" }
}

/// Body of `POST /api/events` and `PUT /api/events/:id`.
nonisolated struct EventInput: Encodable, Sendable {
    let title: String
    let location: String?
    let notes: String?
    /// ISO 8601 instants with an offset, e.g. `2026-11-10T09:00:00+08:00`.
    let startsAt: String
    let endsAt: String
    let allDay: Bool
    /// `FREQ=DAILY|WEEKLY` with optional INTERVAL, UNTIL and COUNT.
    let rrule: String?
}

/// Which events a bulk clear removes.
nonisolated enum ClearScope: String, Codable, Hashable, Sendable {
    case manual, synced, all
}

/// `GET /api/events/clear`: how many events each scope holds.
nonisolated struct ClearCounts: Codable, Hashable, Sendable {
    let manual: Int
    let synced: Int
    let all: Int
}

/// Body of `POST /api/events/clear`.
nonisolated struct ClearRequest: Encodable, Sendable {
    let scope: ClearScope
}

/// Response of `POST /api/events/clear`.
nonisolated struct ClearResult: Codable, Hashable, Sendable {
    let deleted: Int
}

/// Response of `GET /api/system-calendar`, `PUT` and the push and clear routes.
nonisolated struct SystemCalendarStatus: Codable, Hashable, Sendable {
    let enabled: Bool
    /// True when studyPal has a calendar of its own in the system.
    let hasCalendar: Bool
    /// Outcome of the latest push, if there was one.
    let last: Push?

    nonisolated struct Push: Codable, Hashable, Sendable {
        let ok: Bool
        let total: Int?
        let written: Int?
        let removed: Int?
        let message: String?
        /// ISO 8601 instant of the push.
        let at: String
    }
}

/// Body of `PUT /api/system-calendar`.
nonisolated struct SystemCalendarSwitch: Encodable, Sendable {
    let enabled: Bool
}
