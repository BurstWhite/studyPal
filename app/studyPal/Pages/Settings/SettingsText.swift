import Foundation

/// Times and build facts the settings show, written the way the old settings wrote them.
nonisolated enum SettingsText {
    /// `11/10 09:30` in Beijing time, for an instant the core wrote: ISO 8601, or SQLite's UTC text.
    static func shortTime(_ text: String) -> String {
        guard let date = Dates.parseSQLiteUTC(text) else { return text }
        let parts = Dates.calendar.dateComponents([.month, .day], from: date)
        return "\(parts.month!)/\(parts.day!) \(Dates.formatTime(date))"
    }

    /// `studyPal 0.2.1，构建于 2026/11/10 09:30:00`, or 开发模式 for a build without a time.
    static func buildInfo(version: String, builtAt: String) -> String {
        guard !builtAt.isEmpty else { return "开发模式" }
        let built = Dates.parse(builtAt).map(Dates.formatDateTime) ?? builtAt
        return "studyPal \(version)，构建于 \(built)"
    }

    /// `11/10 09:30 写入成功，系统日历里共 12 项`, or the reason a push failed.
    static func pushLine(_ push: SystemCalendarStatus.Push, scope: String) -> String {
        let when = shortTime(push.at)
        guard push.ok else { return "\(when) 写入失败：\(push.message ?? "未知原因")" }
        return "\(when) 写入成功，\(scope)共 \(push.total ?? 0) 项"
    }
}
