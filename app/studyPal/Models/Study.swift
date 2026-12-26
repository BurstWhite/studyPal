import Foundation

/// A planned study block from `GET /api/study-blocks`.
nonisolated struct StudyBlock: Codable, Hashable, Sendable, Identifiable {
    let id: Int
    let assignmentId: Int?
    /// Title of the assignment it belongs to, if any.
    let assignmentTitle: String?
    let course: String?
    let title: String
    /// ISO 8601 instants.
    let start: String
    let end: String
    let minutes: Int
    let done: Bool
}

/// Body of `PATCH /api/study-blocks/:id`. Only the fields that are set change.
nonisolated struct StudyBlockChange: Encodable, Sendable {
    var done: Bool?
    var title: String?
    var startsAt: String?
    var endsAt: String?
}

/// Response of `GET /api/progress`.
nonisolated struct Progress: Codable, Hashable, Sendable {
    let week: Week
    let courses: [CourseProgress]
    /// Open assignments past their deadline.
    let overdue: [ProgressAssignment]
    /// Open assignments due within the next seven days.
    let upcoming: [ProgressAssignment]

    /// The current week, Monday to Sunday in Beijing time.
    nonisolated struct Week: Codable, Hashable, Sendable {
        let start: String
        let blocks: Int
        let blocksDone: Int
        let minutes: Int
        let minutesDone: Int
    }
}

nonisolated struct CourseProgress: Codable, Hashable, Sendable, Identifiable {
    let course: String
    let openAssignments: Int
    let blocks: Int
    let blocksDone: Int

    var id: String { course }
}

nonisolated struct ProgressAssignment: Codable, Hashable, Sendable, Identifiable {
    let id: Int
    let course: String?
    let title: String
    let dueAt: String
    /// Study blocks planned for it, and how many are finished.
    let blocks: Int
    let blocksDone: Int
}
