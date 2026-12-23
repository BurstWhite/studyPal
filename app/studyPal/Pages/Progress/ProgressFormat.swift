import Foundation

/// How the progress page writes numbers, durations and reset times. Pure
/// functions of their inputs, so the page and the tests share them.
nonisolated enum ProgressFormat {
    /// Hours and minutes, e.g. `3 小时 30 分`, `2 小时`, `45 分`.
    static func minutes(_ total: Int) -> String {
        let hours = total / 60
        let rest = total % 60
        if hours == 0 { return "\(rest) 分" }
        return rest == 0 ? "\(hours) 小时" : "\(hours) 小时 \(rest) 分"
    }

    /// Compact token counts: `950`, `12.9K`, `4.2M`.
    static func tokens(_ value: Int) -> String {
        if value < 1000 { return String(value) }
        if value < 1_000_000 {
            return String(format: "%.\(value < 10_000 ? 1 : 0)f", Double(value) / 1000) + "K"
        }
        return String(format: "%.\(value < 10_000_000 ? 1 : 0)f", Double(value) / 1_000_000) + "M"
    }

    /// Share of a block count finished, e.g. `75%`; nil when nothing is planned.
    static func percent(done: Int, total: Int) -> String? {
        guard total > 0 else { return nil }
        return "\(Int((Double(done) / Double(total) * 100).rounded()))%"
    }

    /// How long until a rate-limit window resets, e.g. `2 小时 5 分后重置`.
    static func resetsIn(_ resetsAt: Date, now: Date) -> String {
        let minutes = max(0, Int((resetsAt.timeIntervalSince(now) / 60).rounded()))
        if minutes < 60 { return "\(minutes) 分钟后重置" }
        if minutes < 48 * 60 { return "\(minutes / 60) 小时 \(minutes % 60) 分后重置" }
        return "\(minutes / (24 * 60)) 天后重置"
    }

    /// When a figure was recorded, in Beijing time, e.g. `11/10 09:30`.
    static func recordedAt(_ date: Date) -> String {
        let parts = Dates.calendar.dateComponents([.month, .day], from: date)
        return "\(parts.month!)/\(parts.day!) \(Dates.formatTime(date))"
    }
}

/// How close a rate-limit window is to its limit. Shown with a word as well as a colour.
nonisolated enum LimitLevel: Sendable {
    case normal, high, nearlyFull

    init(usedPercent: Double) {
        if usedPercent >= 90 {
            self = .nearlyFull
        } else if usedPercent >= 75 {
            self = .high
        } else {
            self = .normal
        }
    }

    /// The note shown beside the window's label; nil when there is nothing to warn about.
    var note: String? {
        switch self {
        case .normal: nil
        case .high: "用量较高"
        case .nearlyFull: "即将用完"
        }
    }
}
