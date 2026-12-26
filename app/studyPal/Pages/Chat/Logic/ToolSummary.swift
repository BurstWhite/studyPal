import Foundation

/// A tool call in the user's terms: what the chat calls it, and the details worth
/// showing, such as each study block about to be created.
nonisolated struct ToolSummary: Equatable, Sendable {
    let label: String
    let lines: [String]

    init(label: String, lines: [String] = []) {
        self.label = label
        self.lines = lines
    }

    /// Describes a call by its tool name and input.
    init(name: String, input: JSONValue) {
        switch name {
        case "list_events":
            self.init(label: "查看日程", lines: ToolSummary.range(input))
        case "list_assignments":
            self.init(label: "查看作业")
        case "find_free_slots":
            self.init(label: "查找空档", lines: ToolSummary.range(input))
        case "create_event":
            let details = [
                [
                    ToolSummary.text(input["title"]) ?? "",
                    ToolSummary.when(input["starts_at"], input["ends_at"]),
                    ToolSummary.text(input["location"]),
                ]
                .compactMap { $0 }
                .filter { !$0.isEmpty }
                .joined(separator: " · "),
                ToolSummary.remindersLine(input["reminders_minutes_before"]),
            ]
            self.init(label: "添加日程", lines: details.filter { !$0.isEmpty })
        case "create_study_blocks":
            let blocks = input["blocks"]?.array ?? []
            self.init(
                label: "创建 \(blocks.count) 个学习块",
                lines: blocks.map { block in
                    [
                        ToolSummary.text(block["title"]) ?? "",
                        ToolSummary.when(block["starts_at"], block["ends_at"]),
                        ToolSummary.remindersLine(block["reminders_minutes_before"]),
                    ]
                    .filter { !$0.isEmpty }
                    .joined(separator: " · ")
                }
            )
        case "set_reminders":
            let target = ToolSummary.targetLabel(input["target"])
            let line = ToolSummary.remindersLine(input["minutes_before"])
            self.init(
                label: line.isEmpty ? "取消\(target)的提醒" : "给\(target)设置提醒",
                lines: ["\(target) #\(ToolSummary.itemId(input))", line].filter { !$0.isEmpty }
            )
        case "set_study_block_done":
            let done = input["done"]
            let undone = done == .bool(false)
            self.init(
                label: undone ? "把学习块标记为未完成" : "把学习块标记为已完成",
                lines: ["学习块 #\(ToolSummary.itemId(input))"]
            )
        case "delete_study_block":
            self.init(label: "删除学习块", lines: ["学习块 #\(ToolSummary.itemId(input))"])
        default:
            self.init(label: name)
        }
    }

    /// "提醒：提前 1 天、提前 1 小时", or nothing when no reminders are given.
    private static func remindersLine(_ value: JSONValue?) -> String {
        let minutes = value?.array?.compactMap(\.number).map { Int($0) } ?? []
        return minutes.isEmpty ? "" : "提醒：" + minutes.map(describeLead).joined(separator: "、")
    }

    /// "11/12周四 16:00–17:30" for a time span; empty when either time is not a date.
    private static func when(_ start: JSONValue?, _ end: JSONValue?) -> String {
        guard let from = text(start).flatMap(Dates.parse), let to = text(end).flatMap(Dates.parse) else { return "" }
        return "\(monthDay(from))\(Dates.weekdayLabel(from)) \(Dates.formatTime(from))–\(Dates.formatTime(to))"
    }

    /// "11/12 至 11/14" for a span of days; empty when either end is not a date.
    private static func range(_ input: JSONValue) -> [String] {
        guard let from = text(input["from"]).flatMap(Dates.parse),
              let to = text(input["to"]).flatMap(Dates.parse)
        else { return [] }
        return ["\(monthDay(from)) 至 \(monthDay(to))"]
    }

    private static func monthDay(_ date: Date) -> String {
        let parts = Dates.calendar.dateComponents([.month, .day], from: date)
        return "\(parts.month!)/\(parts.day!)"
    }

    private static let targets = ["event": "日程", "assignment": "作业", "study_block": "学习块"]

    private static func targetLabel(_ value: JSONValue?) -> String {
        text(value).flatMap { targets[$0] } ?? "条目"
    }

    private static func itemId(_ input: JSONValue) -> String {
        text(input["id"]) ?? "?"
    }

    /// The text of a scalar value, as JavaScript would write it; nil for missing, null and empty values.
    private static func text(_ value: JSONValue?) -> String? {
        switch value {
        case .string(let text)?: return text.isEmpty ? nil : text
        case .number(let number)?: return number == number.rounded() ? String(Int(number)) : String(number)
        case .bool(let flag)?: return flag ? "true" : "false"
        default: return nil
        }
    }
}

/// "准时", or "提前 1 天 2 小时 30 分钟" for a reminder that many minutes before.
nonisolated func describeLead(_ minutes: Int) -> String {
    if minutes == 0 { return "准时" }
    let days = minutes / 1440
    let hours = (minutes % 1440) / 60
    let rest = minutes % 60
    let parts = [
        days > 0 ? "\(days) 天" : "",
        hours > 0 ? "\(hours) 小时" : "",
        rest > 0 ? "\(rest) 分钟" : "",
    ].filter { !$0.isEmpty }
    return "提前 " + parts.joined(separator: " ")
}

nonisolated private extension JSONValue {
    subscript(key: String) -> JSONValue? {
        guard case .object(let fields) = self else { return nil }
        return fields[key]
    }

    var array: [JSONValue]? {
        if case .array(let items) = self { return items }
        return nil
    }

    var number: Double? {
        if case .number(let value) = self { return value }
        return nil
    }
}
