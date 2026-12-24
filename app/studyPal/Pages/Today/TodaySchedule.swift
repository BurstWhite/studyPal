import Foundation

/// What the 今天 page works out from the day's events and study blocks. Pure: the
/// time is always passed in, so every rule can be tested.
nonisolated struct TodaySchedule: Sendable {
    /// Assignments due within this long are listed on the page, overdue ones included.
    static let dueSoonWindow: TimeInterval = 48 * 3600
    /// Exams starting within this many days are listed.
    static let examLookaheadDays = 14

    /// Timed events and study blocks of the day, soonest first.
    let items: [TimelineItem]
    /// Titles of the day's all-day events, shown on one line above the timeline.
    let allDayTitles: [String]
    let now: Date

    init(events: [CalendarEntry], blocks: [StudyBlock], now: Date) {
        self.now = now
        let timed = events.filter { !$0.allDay }.compactMap { TimelineItem(.event($0), from: $0.start, to: $0.end) }
        let studyBlocks = blocks.compactMap { TimelineItem(.block($0), from: $0.start, to: $0.end) }
        // Ties keep the order events and blocks came in, as the calendar lists them.
        items = (timed + studyBlocks).enumerated()
            .sorted { ($0.element.start, $0.offset) < ($1.element.start, $1.offset) }
            .map(\.element)
        allDayTitles = events.filter(\.allDay).map(\.title)
    }

    /// The item happening now, if any.
    var current: TimelineItem? {
        items.first { $0.start <= now && $0.end > now }
    }

    /// The first item that has not started yet.
    var next: TimelineItem? {
        items.first { $0.start > now }
    }

    /// The item the banner is about: what is on now, otherwise what comes next.
    var featured: TimelineItem? {
        current ?? next
    }

    /// The banner's first line for the featured item, e.g. `接下来 · 25 分钟后`.
    var bannerLead: String? {
        guard let featured else { return nil }
        if let current { return "正在进行 · 到 \(Dates.formatTime(current.end)) 结束" }
        return "接下来 · \(Self.untilText(featured.start, now: now))"
    }

    /// The banner's last line when something is on now and something follows it.
    var bannerFollowing: String? {
        guard current != nil, let next else { return nil }
        return "之后是 \(Dates.formatTime(next.start)) 的\(next.title)"
    }

    /// The banner's text when nothing is on now and nothing comes next.
    var idleText: String {
        items.isEmpty ? "今天没有安排，可以自由支配。" : "今天的安排都结束了。"
    }

    /// Past events and done study blocks, in order: what the timeline folds away.
    var settled: [TimelineItem] {
        items.filter { $0.isSettled(at: now) }
    }

    /// Everything else, in order: missed blocks, what is on now and what is still to come.
    var open: [TimelineItem] {
        items.filter { !$0.isSettled(at: now) }
    }

    /// Settled items are folded behind a button only when there are two or more; one is shown in place.
    var foldsSettled: Bool {
        settled.count >= 2
    }

    /// The rows shown before any settled item is unfolded.
    var visibleItems: [TimelineItem] {
        foldsSettled ? open : items
    }

    /// The banner's line about tomorrow: the first timed entry that starts tomorrow, e.g.
    /// `明天第一项：10:00 线性代数（甲） · 紫金港西2-101`. Nil when tomorrow has none.
    /// Ties are broken by title and place, so the order of `entries` does not matter.
    static func tomorrowLine(_ entries: [CalendarEntry], now: Date) -> String? {
        let tomorrow = Dates.addDays(Dates.startOfDay(now), 1)
        let candidates = entries.filter { !$0.allDay }.compactMap { entry -> (start: Date, entry: CalendarEntry)? in
            guard let start = Dates.parse(entry.start), Dates.isSameDay(start, tomorrow) else { return nil }
            return (start, entry)
        }
        guard let first = candidates.min(by: { lhs, rhs in
            (lhs.start, lhs.entry.title, lhs.entry.location ?? "") < (rhs.start, rhs.entry.title, rhs.entry.location ?? "")
        }) else { return nil }
        let (start, entry) = (first.start, first.entry)
        let location = entry.location ?? ""
        return "明天第一项：\(Dates.formatTime(start)) \(entry.title)" + (location.isEmpty ? "" : " · \(location)")
    }

    /// Minutes elapsed and in total for an item, for its progress bar.
    static func minutes(of item: TimelineItem, now: Date) -> (done: Int, total: Int) {
        let total = Int(item.end.timeIntervalSince(item.start)) / 60
        let elapsed = Int(now.timeIntervalSince(item.start)) / 60
        return (min(max(elapsed, 0), total), total)
    }

    /// `25 分钟后`, `2 小时 10 分钟后` or `2 小时后`, rounded to the minute.
    static func untilText(_ target: Date, now: Date) -> String {
        let minutes = max(0, Int((target.timeIntervalSince(now) / 60).rounded()))
        if minutes < 60 { return "\(minutes) 分钟后" }
        let rest = minutes % 60
        return "\(minutes / 60) 小时" + (rest > 0 ? " \(rest) 分钟" : "") + "后"
    }

    /// Open assignments due within `dueSoonWindow`, overdue ones included, in the order given.
    static func dueSoon(_ assignments: [Assignment], now: Date) -> [Assignment] {
        assignments.filter { item in
            guard item.status == .open, let due = item.dueAt.flatMap(Dates.parse) else { return false }
            return due.timeIntervalSince(now) <= dueSoonWindow
        }
    }

    /// The exams in `entries` that have not ended yet, soonest first.
    static func exams(_ entries: [CalendarEntry], now: Date) -> [UpcomingExam] {
        entries.compactMap { entry -> UpcomingExam? in
            guard entry.source == "exam",
                  let start = Dates.parse(entry.start),
                  let end = Dates.parse(entry.end), end > now
            else { return nil }
            return UpcomingExam(id: entry.occurrenceID, title: entry.title, location: entry.location,
                                start: start, days: examDays(start, now: now))
        }
        .sorted { $0.start < $1.start }
    }

    /// Whole Beijing days from today to the day of `start`; 0 for today, and for an exam that began earlier.
    static func examDays(_ start: Date, now: Date) -> Int {
        let days = Dates.calendar.dateComponents([.day], from: Dates.startOfDay(now), to: Dates.startOfDay(start)).day ?? 0
        return max(0, days)
    }

    /// The day of the page's date line, e.g. `12 月 23 日 周三`.
    static func dayLabel(_ date: Date) -> String {
        let parts = Dates.calendar.dateComponents([.month, .day], from: date)
        return "\(parts.month!) 月 \(parts.day!) 日 \(Dates.weekdayLabel(date))"
    }
}

/// One item of the timeline: a class, exam or own event, or a study block.
nonisolated struct TimelineItem: Identifiable, Hashable, Sendable {
    enum Kind: Hashable, Sendable {
        case event(CalendarEntry)
        case block(StudyBlock)
    }

    let kind: Kind
    let start: Date
    let end: Date

    /// Returns nil when either time cannot be read.
    init?(_ kind: Kind, from startText: String, to endText: String) {
        guard let start = Dates.parse(startText), let end = Dates.parse(endText) else { return nil }
        self.kind = kind
        self.start = start
        self.end = end
    }

    var id: String {
        switch kind {
        case .event(let entry): "event-\(entry.occurrenceID)"
        case .block(let block): "block-\(block.id)"
        }
    }

    var title: String {
        switch kind {
        case .event(let entry): entry.title
        case .block(let block): block.title
        }
    }

    /// Where it happens: the room of an event, or the course of a study block.
    var place: String? {
        switch kind {
        case .event(let entry): entry.location
        case .block(let block): block.course
        }
    }

    /// The line under the title: what kind of item it is, and its place or assignment.
    var detail: String {
        let parts: [String?]
        switch kind {
        case .event(let entry): parts = [Self.sourceLabel(entry.source), entry.location]
        case .block(let block): parts = ["学习块", block.course, block.assignmentTitle]
        }
        return parts.compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// `09:00–10:35`.
    var timeText: String {
        "\(Dates.formatTime(start))–\(Dates.formatTime(end))"
    }

    /// The study block, if this item is one.
    var block: StudyBlock? {
        if case .block(let block) = kind { block } else { nil }
    }

    var isDone: Bool {
        block?.done ?? false
    }

    func isPast(at now: Date) -> Bool {
        end <= now
    }

    /// Whether the row reads as finished: an event that has ended, or a study block that is done.
    func isFinished(at now: Date) -> Bool {
        block == nil ? isPast(at: now) : isDone
    }

    /// Past and finished: the timeline folds these away.
    func isSettled(at now: Date) -> Bool {
        isPast(at: now) && isFinished(at: now)
    }

    /// A study block whose time has passed without being ticked.
    func isMissed(at now: Date) -> Bool {
        isPast(at: now) && !isFinished(at: now)
    }

    /// The label of an event's source: 考试, 日程 for the user's own, or 课程.
    static func sourceLabel(_ source: String) -> String {
        switch source {
        case "exam": "考试"
        case "manual": "日程"
        default: "课程"
        }
    }
}

/// An exam within the lookahead, ready to show.
nonisolated struct UpcomingExam: Identifiable, Hashable, Sendable {
    let id: String
    let title: String
    let location: String?
    let start: Date
    /// Whole days from today; 0 for today.
    let days: Int

    /// `今天`, `明天` or `3 天后`.
    var dayText: String {
        switch days {
        case 0: "今天"
        case 1: "明天"
        default: "\(days) 天后"
        }
    }

    /// Exams within three days are shown as urgent.
    var isUrgent: Bool {
        days <= 3
    }

    /// `12/31 08:00 · 紫金港东2-101`.
    var detail: String {
        let parts = Dates.calendar.dateComponents([.month, .day], from: start)
        let when = "\(parts.month!)/\(parts.day!) \(Dates.formatTime(start))"
        return [when, location].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }
}
