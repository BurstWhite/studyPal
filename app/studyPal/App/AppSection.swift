import Foundation

/// The top-level pages. The Mac shows them in a sidebar, the iPhone in tabs.
nonisolated enum AppSection: String, CaseIterable, Identifiable, Sendable {
    case today, calendar, deadlines, chat, progress, me

    var id: String { rawValue }

    var title: String {
        switch self {
        case .today: "今天"
        case .calendar: "日程"
        case .deadlines: "作业"
        case .chat: "对话"
        case .progress: "进度"
        case .me: "我的"
        }
    }

    var systemImage: String {
        switch self {
        case .today: "sun.max"
        case .calendar: "calendar"
        case .deadlines: "checklist"
        case .chat: "bubble.left.and.bubble.right"
        case .progress: "chart.bar.xaxis"
        case .me: "person.crop.circle"
        }
    }

    /// The sidebar of the Mac app. Progress and settings sit here.
    static let macSections: [AppSection] = [.today, .calendar, .deadlines, .chat, .progress]

    /// The tabs of the iPhone app. Progress and settings live under 我的.
    static let phoneTabs: [AppSection] = [.today, .calendar, .deadlines, .chat, .me]
}
