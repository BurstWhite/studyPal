import SwiftUI

/// One assignment in the list: its checkbox, title, course and deadline, and a
/// tag for how long is left. On the iPhone the title pushes the detail page.
struct DeadlineRow: View {
    let item: Assignment
    let now: Date
    let busy: Bool
    let onToggleDone: (Bool) -> Void

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            CompletionCheckbox(title: item.title, isDone: item.status == .done, busy: busy, onChange: onToggleDone)
            #if os(iOS)
            NavigationLink(value: item.id) {
                text
            }
            #else
            text
            #endif
        }
        #if os(macOS)
        .padding(.vertical, 4)
        #endif
    }

    private var text: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text(item.title)
                    .font(.body.weight(.medium))
                    .foregroundStyle(item.status == .open ? Palette.foreground : Palette.mutedText)
                    .strikethrough(item.status != .open)
                    .compactLineLimit(2)
                Text(Deadlines.listLine(item))
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(Palette.mutedText)
                    .compactLineLimit(1)
                #if os(iOS)
                tags
                #endif
            }
            #if os(macOS)
            Spacer(minLength: 8)
            tags
            #endif
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
    }

    private var tags: some View {
        HStack(spacing: 6) {
            if item.status == .dismissed {
                Tag("已忽略")
            }
            if item.status == .open, let due = item.dueAt.flatMap(Dates.parse) {
                Tag(Deadlines.remaining(until: due, now: now).text, tone: Deadlines.tone(for: due, now: now))
            }
        }
    }
}
