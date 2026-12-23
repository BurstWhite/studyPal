import Foundation

/// How an event repeats. The labels and rules are the ones the apps have always used.
nonisolated enum EventRepeat: String, CaseIterable, Identifiable, Sendable {
    case never, daily, weekly, biweekly

    var id: String { rawValue }

    var label: String {
        switch self {
        case .never: "不重复"
        case .daily: "每天"
        case .weekly: "每周"
        case .biweekly: "每两周"
        }
    }

    /// The recurrence rule without an end, or nil for an event that does not repeat.
    var rule: String? {
        switch self {
        case .never: nil
        case .daily: "FREQ=DAILY"
        case .weekly: "FREQ=WEEKLY"
        case .biweekly: "FREQ=WEEKLY;INTERVAL=2"
        }
    }

    private static let utc: Calendar = {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return calendar
    }()

    /// Reads a stored rule: how often the event repeats, and the instant its
    /// repetition ends, if it has an end.
    static func read(_ rrule: String?) -> (kind: EventRepeat, until: Date?) {
        guard let rrule else { return (.never, nil) }
        let interval = rrule.firstMatch(of: /INTERVAL=(\d+)/)?.1 ?? "1"
        let kind: EventRepeat = rrule.contains("FREQ=DAILY") ? .daily : interval == "2" ? .biweekly : .weekly
        guard let match = rrule.firstMatch(of: /UNTIL=(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z/) else {
            return (kind, nil)
        }
        let (_, year, month, day, hour, minute, second) = match.output
        let until = utc.date(from: DateComponents(
            year: Int(year), month: Int(month), day: Int(day),
            hour: Int(hour), minute: Int(minute), second: Int(second)))
        return (kind, until)
    }
}

/// Why a calendar item cannot be saved yet. The message is shown to the user.
nonisolated enum CalendarProblem: String, Error, LocalizedError, Sendable {
    case blankTitle = "请填写标题"
    case endBeforeStart = "结束时间必须晚于开始时间"
    case untilBeforeStart = "重复截止日期不能早于开始时间"

    var errorDescription: String? { rawValue }
}

/// The fields of an event in the editor, before they are checked and sent to the core.
nonisolated struct EventDraft: Sendable {
    var title = ""
    var location = ""
    var notes = ""
    var allDay = false
    /// The first day of an all-day event, or the start instant.
    var start: Date
    /// The end instant, or for an all-day event the last day it covers.
    var end: Date
    var recurrence = EventRepeat.never
    /// The last day a repeating event repeats on; nil for no end.
    var lastDay: Date?

    /// A new event of one hour, starting at `start`.
    init(starting start: Date) {
        self.start = start
        end = start.addingTimeInterval(60 * 60)
    }

    /// The draft for an existing event, with its dates as the editor shows them.
    init(editing entry: CalendarEntry) {
        title = entry.title
        location = entry.location ?? ""
        notes = entry.notes ?? ""
        allDay = entry.allDay
        let start = Dates.parse(entry.series.startsAt) ?? Date()
        let stored = Dates.parse(entry.series.endsAt) ?? start
        self.start = start
        // All-day events are stored with an exclusive end; the editor shows the last day.
        end = entry.allDay ? Dates.addDays(stored, -1) : stored
        let rule = EventRepeat.read(entry.series.rrule)
        recurrence = rule.kind
        lastDay = rule.until.map(Dates.startOfDay)
    }

    /// Moves the start and keeps the length: the end moves by the same amount.
    mutating func setStart(_ newStart: Date) {
        end = end.addingTimeInterval(newStart.timeIntervalSince(start))
        start = newStart
    }

    /// Switches between all-day and timed. A timed event that comes from an all-day
    /// one starts at nine and ends at ten, as the Mac editor always set them.
    mutating func setAllDay(_ on: Bool) {
        if on {
            start = Dates.startOfDay(start)
            end = Dates.startOfDay(end)
        } else {
            start = Dates.calendar.date(bySettingHour: 9, minute: 0, second: 0, of: start) ?? start
            end = Dates.calendar.date(bySettingHour: 10, minute: 0, second: 0, of: end) ?? end
        }
        allDay = on
    }

    /// The request body for saving the event. Throws the problem to show instead.
    func requestBody() throws -> EventInput {
        guard !title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw CalendarProblem.blankTitle
        }
        // All-day events start at midnight and end, exclusively, the day after their last day.
        let begin = allDay ? Dates.startOfDay(start) : start
        let finish = allDay ? Dates.addDays(Dates.startOfDay(end), 1) : end
        guard finish > begin else { throw CalendarProblem.endBeforeStart }

        var rrule = recurrence.rule
        if let base = rrule, let lastDay {
            // The repetition runs through the end of the last day.
            let until = Dates.addDays(Dates.startOfDay(lastDay), 1).addingTimeInterval(-1)
            guard until >= begin else { throw CalendarProblem.untilBeforeStart }
            rrule = base + ";UNTIL=" + Self.utcStamp(until)
        }
        return EventInput(
            title: title,
            location: location,
            notes: notes,
            startsAt: Dates.localISO(begin),
            endsAt: Dates.localISO(finish),
            allDay: allDay,
            rrule: rrule)
    }

    /// A UTC instant in the form an RRULE's UNTIL uses, e.g. `20261231T155959Z`.
    private static func utcStamp(_ date: Date) -> String {
        Dates.isoInstant(date)
            .replacing(/[-:]/, with: "")
            .replacing(/\.\d{3}Z$/, with: "Z")
    }
}
