import SwiftUI

/// Assignments due within the next 48 hours, overdue ones included: each with its
/// course and deadline, how long is left, and a button that asks the assistant for a study plan.
struct TodayDueSoonCard: View {
    let items: [Assignment]
    let now: Date
    /// Whether the assignments have arrived, so an empty list can be said to be empty.
    let loaded: Bool
    let onPlan: (Assignment) -> Void

    var body: some View {
        SectionCard("48 小时内到期") {
            if loaded && items.isEmpty {
                EmptyNote("48 小时内没有到期的作业。")
            } else {
                VStack(spacing: 0) {
                    ForEach(items) { item in
                        DueSoonRow(item: item, now: now, onPlan: { onPlan(item) })
                        if item.id != items.last?.id {
                            Divider()
                        }
                    }
                }
            }
        }
    }
}

private struct DueSoonRow: View {
    let item: Assignment
    let now: Date
    let onPlan: () -> Void

    var body: some View {
        #if os(macOS)
        AdaptiveRow {
            texts
            remainingTag
            planButton
        }
        .padding(.vertical, 10)
        #else
        // Beside the button there is no room for a course with its deadline, so they get their own lines.
        VStack(alignment: .leading, spacing: 8) {
            texts
            AdaptiveRow {
                remainingTag
                    .frame(maxWidth: .infinity, alignment: .leading)
                planButton
            }
        }
        .padding(.vertical, 10)
        #endif
    }

    private var texts: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(item.title)
                .font(.body.weight(.medium))
                .compactLineLimit(2)
            Text(Deadlines.listLine(item))
                .font(.caption.monospacedDigit())
                .foregroundStyle(Palette.mutedText)
                .compactLineLimit(2)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var planButton: some View {
        Button("生成计划", systemImage: "sparkles", action: onPlan)
            .buttonStyle(.bordered)
    }

    @ViewBuilder
    private var remainingTag: some View {
        if let due = item.dueAt.flatMap(Dates.parse) {
            let remaining = Deadlines.remaining(until: due, now: now)
            Tag(remaining.text, tone: Deadlines.tone(for: due, now: now))
        }
    }
}
