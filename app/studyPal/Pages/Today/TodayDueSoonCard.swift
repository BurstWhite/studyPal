import SwiftUI

/// Assignments due within the next 48 hours, overdue ones included, each with a
/// button that asks the assistant for a study plan.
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
        HStack(alignment: .center, spacing: 12) {
            Image(systemName: "doc.text")
                .font(.title3)
                .foregroundStyle(Palette.onJadeSoft)
                .frame(width: 40, height: 40)
                .background(Palette.jadeSoft, in: RoundedRectangle(cornerRadius: 10))
                .accessibilityHidden(true)
            AdaptiveRow {
                VStack(alignment: .leading, spacing: 4) {
                    Text(item.title)
                        .font(.body.weight(.medium))
                        .compactLineLimit(1)
                    Text(item.course ?? "未归类")
                        .font(.caption)
                        .foregroundStyle(Palette.mutedText)
                        .compactLineLimit(1)
                    if let due = item.dueAt.flatMap(Dates.parse) {
                        let remaining = Deadlines.remaining(until: due, now: now)
                        Tag(remaining.text, tone: Deadlines.tone(for: due, now: now))
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Button("生成计划", systemImage: "sparkles", action: onPlan)
                    .buttonStyle(.bordered)
            }
        }
        .padding(.vertical, 10)
    }
}
