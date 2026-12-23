import Foundation

/// The fields of a study block in its editor, before they are checked and sent to the core.
nonisolated struct StudyBlockDraft: Sendable {
    var title: String
    var start: Date
    var end: Date

    init(block: StudyBlock) {
        title = block.title
        start = Dates.parse(block.start) ?? Date()
        end = Dates.parse(block.end) ?? start
    }

    /// Moves the start and keeps the length: the end moves by the same amount.
    mutating func setStart(_ newStart: Date) {
        end = end.addingTimeInterval(newStart.timeIntervalSince(start))
        start = newStart
    }

    /// The change that saves the title and the times. Throws the problem to show instead.
    func change() throws -> StudyBlockChange {
        guard !title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw CalendarProblem.blankTitle
        }
        guard end > start else { throw CalendarProblem.endBeforeStart }
        return StudyBlockChange(title: title, startsAt: Dates.localISO(start), endsAt: Dates.localISO(end))
    }
}
