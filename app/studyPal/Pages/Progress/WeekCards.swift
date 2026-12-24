import SwiftUI

/// This week's study blocks: the share finished as a ring, and the blocks and minutes
/// studied against the plan. Says what to do instead when nothing is planned.
struct WeekCard: View {
    let week: Progress.Week

    var body: some View {
        SectionCard("本周学习") {
            AdaptiveRow {
                Ring(done: week.blocksDone, total: week.blocks, label: "本周学习块", size: 136) {
                    VStack(spacing: 2) {
                        Text(ProgressFormat.percent(done: week.blocksDone, total: week.blocks) ?? "–")
                            .font(.title.weight(.semibold))
                            .monospacedDigit()
                        Text("完成率")
                            .font(.caption)
                            .foregroundStyle(Palette.mutedText)
                    }
                }
                .padding(.trailing, 12)
                if week.blocks == 0 {
                    Text("本周还没有安排学习块。在「作业」页点「生成计划」，助手会帮你排进空档。")
                        .font(.callout)
                        .foregroundStyle(Palette.mutedText)
                        .frame(maxWidth: .infinity, alignment: .leading)
                } else {
                    VStack(alignment: .leading, spacing: 16) {
                        WeekFact(label: "学习块", value: "\(week.blocksDone) / \(week.blocks)")
                        WeekFact(
                            label: "学习时间",
                            value: ProgressFormat.minutes(week.minutesDone),
                            detail: "计划 \(ProgressFormat.minutes(week.minutes))")
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
        }
    }
}

/// A small muted label over a semibold value, with an optional caption under it.
private struct WeekFact: View {
    let label: String
    let value: String
    var detail: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label)
                .font(.caption)
                .foregroundStyle(Palette.mutedText)
            Text(value)
                .font(.title3.weight(.semibold))
                .monospacedDigit()
            if let detail {
                Text(detail)
                    .font(.caption)
                    .monospacedDigit()
                    .foregroundStyle(Palette.mutedText)
            }
        }
        .accessibilityElement(children: .combine)
    }
}
