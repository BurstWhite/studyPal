import Foundation

/// How deadlines are described and assignments are sorted into lists.
nonisolated enum Deadlines {
    private static let hour: TimeInterval = 3600
    private static let week: TimeInterval = 7 * 24 * hour

    /// How far away a deadline is, in words, and whether it needs attention now.
    static func remaining(until due: Date, now: Date) -> (text: String, urgent: Bool) {
        let left = due.timeIntervalSince(now)
        if left <= 0 { return ("已截止", true) }
        let hours = left / hour
        if hours < 1 { return ("还剩 \(max(1, Int((hours * 60).rounded()))) 分钟", true) }
        if hours < 48 { return ("还剩 \(Int(hours.rounded())) 小时", hours <= 24) }
        return ("还剩 \(Int(hours / 24)) 天", false)
    }

    /// Tag colour for a deadline: red when urgent, amber within a week.
    static func tone(for due: Date, now: Date) -> Tag.Tone {
        if remaining(until: due, now: now).urgent { return .danger }
        return due.timeIntervalSince(now) <= week ? .warn : .neutral
    }

    /// The line under an assignment's title: its course, and when it is due.
    static func listLine(_ item: Assignment) -> String {
        let due = item.dueAt.flatMap(Dates.parse).map { "\(Dates.shortDueLabel($0)) 截止" } ?? "没有截止时间"
        return [item.course, due].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// Whether an assignment matches a search for its title or course.
    static func matches(_ item: Assignment, query: String) -> Bool {
        let needle = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return needle.isEmpty || item.title.lowercased().contains(needle)
            || (item.course ?? "").lowercased().contains(needle)
    }

    /// Assignments by status, and the open ones by how soon they are due.
    struct Lists: Sendable {
        var open: [Assignment] = []
        var done: [Assignment] = []
        var dismissed: [Assignment] = []
        /// Open and due within seven days, or already overdue.
        var thisWeek: [Assignment] = []
        var overdue: [Assignment] = []
        var soon: [Assignment] = []
        var later: [Assignment] = []
        var undated: [Assignment] = []

        init(_ all: [Assignment], now: Date) {
            for item in all {
                switch item.status {
                case .done: done.append(item)
                case .dismissed: dismissed.append(item)
                case .open: open.append(item)
                case .other: break
                }
            }
            for item in open {
                guard let due = item.dueAt.flatMap(Dates.parse) else {
                    undated.append(item)
                    continue
                }
                let left = due.timeIntervalSince(now)
                if left <= week { thisWeek.append(item) }
                if left <= 0 {
                    overdue.append(item)
                } else if left <= week {
                    soon.append(item)
                } else {
                    later.append(item)
                }
            }
        }
    }
}
