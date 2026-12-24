import SwiftUI

/// Open assignments that are overdue, or due within a week, with their deadlines and planned blocks.
struct AssignmentProgressCard: View {
    let title: String
    let items: [ProgressAssignment]
    let isOverdue: Bool

    var body: some View {
        SectionCard(title, accessory: {
            if !items.isEmpty {
                Tag("\(items.count) 项", tone: isOverdue ? .danger : .neutral)
            }
        }, content: {
            if items.isEmpty {
                EmptyNote("未来 7 天没有到期的作业。")
            } else {
                // The deadline tags count down, so the list is redrawn every minute.
                TimelineView(.everyMinute) { context in
                    VStack(alignment: .leading, spacing: 0) {
                        ForEach(items.indices, id: \.self) { index in
                            if index > 0 { Divider().padding(.vertical, 10) }
                            AssignmentProgressRow(item: items[index], now: context.date)
                        }
                    }
                }
            }
        })
    }
}

private struct AssignmentProgressRow: View {
    let item: ProgressAssignment
    let now: Date

    private var due: Date? { Dates.parse(item.dueAt) }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            AdaptiveRow(alignment: .firstTextBaseline) {
                Text(item.title)
                    .font(.body.weight(.medium))
                    .compactLineLimit(2)
                    .frame(maxWidth: .infinity, alignment: .leading)
                if let due {
                    Tag(Deadlines.remaining(until: due, now: now).text, tone: Deadlines.tone(for: due, now: now))
                }
            }
            Text(subtitle)
                .font(.caption)
                .monospacedDigit()
                .foregroundStyle(Palette.mutedText)
                .compactLineLimit(1)
            blocks
        }
    }

    private var subtitle: String {
        let deadline = due.map { "\(Dates.shortDueLabel($0)) 截止" }
        return [item.course, deadline].compactMap { $0 }.joined(separator: " · ")
    }

    @ViewBuilder
    private var blocks: some View {
        if item.blocks == 0 {
            Text("还没有安排学习块")
                .font(.caption)
                .foregroundStyle(Palette.mutedText)
        } else {
            VStack(alignment: .leading, spacing: 4) {
                Text("学习块 \(item.blocksDone) / \(item.blocks)")
                    .font(.caption)
                    .monospacedDigit()
                    .foregroundStyle(Palette.mutedText)
                Meter(done: item.blocksDone, total: item.blocks, label: "\(item.title) 的学习块")
            }
        }
    }
}
