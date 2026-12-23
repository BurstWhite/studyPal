import Foundation

/// Dates for the calendar and the API. Everything is shown in Beijing time, the
/// zone the university's timetable and deadlines are in.
nonisolated enum Dates {
    static let beijing = TimeZone(secondsFromGMT: 8 * 3600)!

    /// The Gregorian calendar in Beijing time, weeks starting on Monday.
    static var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = beijing
        calendar.firstWeekday = 2
        return calendar
    }

    // ISO8601DateFormatter is safe to use from several threads, and slow to make.
    nonisolated(unsafe) private static let withMilliseconds = isoFormatter([.withInternetDateTime, .withFractionalSeconds])
    nonisolated(unsafe) private static let withSeconds = isoFormatter([.withInternetDateTime])
    nonisolated(unsafe) private static let inBeijing = isoFormatter([.withInternetDateTime], beijing)

    private static func isoFormatter(
        _ options: ISO8601DateFormatter.Options, _ zone: TimeZone = .gmt
    ) -> ISO8601DateFormatter {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = options
        formatter.timeZone = zone
        return formatter
    }

    private static let weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"]

    // MARK: Parsing and formatting the API's strings

    /// Parses an ISO 8601 instant, with or without milliseconds, and with `Z` or an offset.
    /// Also reads SQLite's `YYYY-MM-DD HH:mm:ss` as Beijing time.
    static func parse(_ text: String) -> Date? {
        for formatter in [withMilliseconds, withSeconds] {
            if let date = formatter.date(from: text) { return date }
        }
        guard let parts = text.wholeMatch(of: /(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})/) else { return nil }
        let (year, month, day) = (Int(parts.1)!, Int(parts.2)!, Int(parts.3)!)
        let (hour, minute, second) = (Int(parts.4)!, Int(parts.5)!, Int(parts.6)!)
        return calendar.date(from: DateComponents(year: year, month: month, day: day, hour: hour, minute: minute, second: second))
    }

    /// Parses SQLite's `datetime('now')` text, which is UTC.
    static func parseSQLiteUTC(_ text: String) -> Date? {
        if text.contains("T") { return parse(text) }
        return parse(text.replacingOccurrences(of: " ", with: "T") + "Z")
    }

    /// An instant as the API writes it: UTC with milliseconds, like JavaScript's `toISOString`.
    static func isoInstant(_ date: Date) -> String {
        withMilliseconds.string(from: date)
    }

    /// An instant with the Beijing offset, e.g. `2026-11-10T09:00:00+08:00`, for sending to the API.
    static func localISO(_ date: Date) -> String {
        inBeijing.string(from: date)
    }

    /// `YYYY-MM-DD`, the value format of date fields.
    static func dateInput(_ date: Date) -> String {
        let parts = calendar.dateComponents([.year, .month, .day], from: date)
        return String(format: "%04d-%02d-%02d", parts.year!, parts.month!, parts.day!)
    }

    /// `YYYY-MM-DDTHH:mm`, the value format of date-time fields.
    static func dateTimeInput(_ date: Date) -> String {
        let parts = calendar.dateComponents([.hour, .minute], from: date)
        return "\(dateInput(date))T" + String(format: "%02d:%02d", parts.hour!, parts.minute!)
    }

    /// Reads `YYYY-MM-DD` as Beijing midnight.
    static func fromDateInput(_ text: String) -> Date? {
        guard let parts = text.wholeMatch(of: /(\d{4})-(\d{2})-(\d{2})/) else { return nil }
        return calendar.date(from: DateComponents(year: Int(parts.1), month: Int(parts.2), day: Int(parts.3)))
    }

    /// Reads `YYYY-MM-DDTHH:mm` as Beijing time.
    static func fromDateTimeInput(_ text: String) -> Date? {
        guard let parts = text.wholeMatch(of: /(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/) else { return nil }
        return calendar.date(from: DateComponents(
            year: Int(parts.1), month: Int(parts.2), day: Int(parts.3), hour: Int(parts.4), minute: Int(parts.5)))
    }

    // MARK: Calendar arithmetic

    static func addDays(_ date: Date, _ days: Int) -> Date {
        calendar.date(byAdding: .day, value: days, to: date) ?? date
    }

    static func startOfDay(_ date: Date) -> Date {
        calendar.startOfDay(for: date)
    }

    /// Monday 00:00 of the week containing `date`.
    static func startOfWeek(_ date: Date) -> Date {
        calendar.dateInterval(of: .weekOfYear, for: date)?.start ?? startOfDay(date)
    }

    static func isSameDay(_ a: Date, _ b: Date) -> Bool {
        calendar.isDate(a, inSameDayAs: b)
    }

    // MARK: Labels

    /// `HH:mm`.
    static func formatTime(_ date: Date) -> String {
        let parts = calendar.dateComponents([.hour, .minute], from: date)
        return String(format: "%02d:%02d", parts.hour!, parts.minute!)
    }

    /// `2026/11/10 09:00:00`, the form the settings page shows build times in.
    static func formatDateTime(_ date: Date) -> String {
        let parts = calendar.dateComponents([.year, .month, .day, .hour, .minute, .second], from: date)
        return "\(parts.year!)/\(parts.month!)/\(parts.day!) "
            + String(format: "%02d:%02d:%02d", parts.hour!, parts.minute!, parts.second!)
    }

    /// `周一` to `周日`.
    static func weekdayLabel(_ date: Date) -> String {
        weekdays[calendar.component(.weekday, from: date) - 1]
    }

    /// `11/10周二 17:30`, for a deadline in a message.
    static func shortDueLabel(_ date: Date) -> String {
        let parts = calendar.dateComponents([.month, .day], from: date)
        return "\(parts.month!)/\(parts.day!)\(weekdayLabel(date)) \(formatTime(date))"
    }

    /// `2026 年 11 月 9 日 – 15 日` for the week starting on `weekStart`.
    static func formatRange(_ weekStart: Date) -> String {
        let last = addDays(weekStart, 6)
        let first = calendar.dateComponents([.year, .month, .day], from: weekStart)
        let end = calendar.dateComponents([.month, .day], from: last)
        let head = "\(first.year!) 年 \(first.month!) 月 \(first.day!) 日"
        let tail = end.month == first.month ? "\(end.day!) 日" : "\(end.month!) 月 \(end.day!) 日"
        return "\(head) – \(tail)"
    }
}
