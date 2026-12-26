import Foundation

/// The filters of the 作业 page. Each one chooses which assignments are listed.
nonisolated enum DeadlineFilter: String, CaseIterable, Identifiable, Sendable {
    case open, week, done, dismissed

    var id: String { rawValue }

    var title: String {
        switch self {
        case .open: "待完成"
        case .week: "7 天内到期"
        case .done: "已完成"
        case .dismissed: "已忽略"
        }
    }

    /// How many assignments the filter lists before the search is applied.
    func count(in lists: Deadlines.Lists) -> Int {
        switch self {
        case .open: lists.open.count
        case .week: lists.thisWeek.count
        case .done: lists.done.count
        case .dismissed: lists.dismissed.count
        }
    }

    /// The sections the filter lists, with the search applied. Sections left empty are dropped.
    func sections(_ lists: Deadlines.Lists, query: String) -> [DeadlineSection] {
        let groups: [DeadlineSection]
        switch self {
        case .open:
            groups = [
                DeadlineSection(title: "已截止", items: lists.overdue, isOverdue: true),
                DeadlineSection(title: "7 天内到期", items: lists.soon),
                DeadlineSection(title: "之后", items: lists.later),
                DeadlineSection(title: "没有截止时间", items: lists.undated),
            ]
        case .week:
            groups = [DeadlineSection(title: title, items: lists.thisWeek)]
        case .done:
            groups = [DeadlineSection(title: title, items: lists.done)]
        case .dismissed:
            groups = [DeadlineSection(title: title, items: lists.dismissed)]
        }
        return groups.compactMap { group in
            let items = group.items.filter { Deadlines.matches($0, query: query) }
            return items.isEmpty ? nil : DeadlineSection(title: group.title, items: items, isOverdue: group.isOverdue)
        }
    }
}

/// A titled group of assignments on the 作业 page.
nonisolated struct DeadlineSection: Identifiable, Sendable {
    let title: String
    let items: [Assignment]
    /// Overdue items are headed in the warning colour.
    var isOverdue = false

    var id: String { title }
}

/// Something the user can do with an assignment, from its menu, its swipe actions or its detail.
nonisolated enum DeadlineCommand: String, CaseIterable, Identifiable, Sendable {
    case complete, reopen, ignore, restore, plan, openPlatform, delete

    var id: String { rawValue }

    var title: String {
        switch self {
        case .complete: "标记为完成"
        case .reopen: "重新打开"
        case .ignore: "忽略"
        case .restore: "恢复"
        case .plan: "生成计划"
        case .openPlatform: "在学在浙大打开"
        case .delete: "删除"
        }
    }

    var systemImage: String {
        switch self {
        case .complete: "checkmark.circle"
        case .reopen: "arrow.uturn.backward.circle"
        case .ignore: "eye.slash"
        case .restore: "arrow.uturn.backward"
        case .plan: "sparkles"
        case .openPlatform: "safari"
        case .delete: "trash"
        }
    }

    /// The commands that make sense for an item, in menu order. Synced items cannot be deleted,
    /// and only the user's own items can; the course platform's page opens for any item that has one.
    static func available(for item: Assignment) -> [DeadlineCommand] {
        var commands: [DeadlineCommand]
        switch item.status {
        case .open: commands = item.isManual ? [.complete, .plan] : [.complete, .plan, .ignore]
        case .done: commands = [.reopen]
        case .dismissed: commands = [.restore]
        case .other: commands = []
        }
        if item.url != nil { commands.append(.openPlatform) }
        if item.isManual { commands.append(.delete) }
        return commands
    }
}
