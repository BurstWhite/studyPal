import SwiftUI

/// The conversations, newest first. The Mac selects one; the iPhone pushes to it.
/// A running conversation shows a spinner and cannot be deleted until its reply is done.
struct ChatList<Header: View>: View {
    let chats: [ChatSummary]
    let running: Set<Int>
    @Binding var selected: Int?
    let onDelete: (ChatSummary) -> Void
    /// Shown above the conversations, such as the notice that no model service exists yet.
    let header: Header

    var body: some View {
        #if os(macOS)
        List(selection: $selected) {
            header
            ForEach(chats) { chat in
                ChatRow(chat: chat, running: running.contains(chat.id))
                    .sidebarHover(isSelected: chat.id == selected)
                    .tag(chat.id)
                    .contextMenu {
                        Button("删除", role: .destructive) { onDelete(chat) }
                            .disabled(running.contains(chat.id))
                    }
            }
        }
        .listStyle(.sidebar)
        // Without a minimum, a conversation added at the top is cut off at one line.
        .environment(\.defaultMinListRowHeight, 44)
        #else
        List {
            header
            ForEach(chats) { chat in
                Button {
                    selected = chat.id
                } label: {
                    ChatRow(chat: chat, running: running.contains(chat.id))
                }
                .buttonStyle(.plain)
                .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                    Button(role: .destructive) {
                        onDelete(chat)
                    } label: {
                        Label("删除", systemImage: "trash")
                    }
                    .disabled(running.contains(chat.id))
                }
            }
            .listRowBackground(Palette.card)
        }
        .pageBackground()
        #endif
    }
}

/// One conversation in the list: its title, when it was last used, and whether it is replying.
struct ChatRow: View {
    let chat: ChatSummary
    let running: Bool

    var body: some View {
        HStack(spacing: 10) {
            VStack(alignment: .leading, spacing: 3) {
                Text(chat.title.isEmpty ? "新对话" : chat.title)
                    .lineLimit(1)
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(Palette.mutedText)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)
            if running {
                ProgressView()
                    .controlSize(.small)
                    .accessibilityLabel("正在回复")
            }
        }
        .padding(.vertical, 4)
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
    }

    /// When it was last used on the Mac; on the iPhone also the model, when one was picked.
    private var subtitle: String {
        let time = ChatRow.updatedLabel(chat.updatedAt)
        #if os(macOS)
        return time
        #else
        return time + (chat.model.map { " · \($0)" } ?? "")
        #endif
    }

    /// `今天 16:00`, `昨天 16:00` or `11/12 16:00` in Beijing time, for a time the core stored in UTC.
    static func updatedLabel(_ stored: String, now: Date = .now) -> String {
        guard let date = Dates.parseSQLiteUTC(stored) else { return "" }
        let time = Dates.formatTime(date)
        if Dates.isSameDay(date, now) { return "今天 \(time)" }
        if Dates.isSameDay(date, Dates.addDays(Dates.startOfDay(now), -1)) { return "昨天 \(time)" }
        let parts = Dates.calendar.dateComponents([.month, .day], from: date)
        return "\(parts.month!)/\(parts.day!) \(time)"
    }
}
