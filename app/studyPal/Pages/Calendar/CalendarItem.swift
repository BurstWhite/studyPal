import Foundation

/// The colour family of a calendar entry: courses, the user's own events,
/// study blocks and exams.
nonisolated enum CalendarCategory: CaseIterable, Sendable {
    case course, own, study, exam

    /// The name the legend shows.
    var label: String {
        switch self {
        case .course: "课程"
        case .own: "日程"
        case .study: "学习块"
        case .exam: "考试"
        }
    }
}

/// One entry on the calendar: an occurrence of an event, or a study block. The
/// dates are read once, when the entries arrive, so the views never parse text.
nonisolated struct CalendarItem: Identifiable, Sendable {
    /// What the entry was read from. The editors need the original.
    enum Origin: Sendable {
        case event(CalendarEntry)
        case block(StudyBlock)
    }

    let id: String
    let origin: Origin
    let title: String
    let start: Date
    let end: Date
    let allDay: Bool
    let location: String?
    let category: CalendarCategory

    /// Whether this is a study block that is finished.
    var isDone: Bool {
        if case .block(let block) = origin { block.done } else { false }
    }

    /// One occurrence of an event. Nil when its times cannot be read.
    init?(entry: CalendarEntry) {
        guard let start = Dates.parse(entry.start), let end = Dates.parse(entry.end) else { return nil }
        id = entry.occurrenceID
        origin = .event(entry)
        title = entry.title
        self.start = start
        self.end = end
        allDay = entry.allDay
        location = entry.location.flatMap { $0.isEmpty ? nil : $0 }
        if entry.source == "exam" {
            category = .exam
        } else {
            category = entry.isManual ? .own : .course
        }
    }

    /// A study block. Nil when its times cannot be read.
    init?(block: StudyBlock) {
        guard let start = Dates.parse(block.start), let end = Dates.parse(block.end) else { return nil }
        id = "block-\(block.id)"
        origin = .block(block)
        title = block.title
        self.start = start
        self.end = end
        allDay = false
        location = nil
        category = .study
    }
}
