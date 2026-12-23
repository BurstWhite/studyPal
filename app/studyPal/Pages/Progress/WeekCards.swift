import SwiftUI

/// This week's study blocks as a ring, with the share finished.
struct WeekRingCard: View {
    let week: Progress.Week

    var body: some View {
        SectionCard("本周学习块", systemImage: "checkmark.circle") {
            HStack(alignment: .center, spacing: 24) {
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
                Text(explanation)
                    .font(.callout)
                    .foregroundStyle(Palette.mutedText)
                    .monospacedDigit()
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }

    private var explanation: String {
        week.blocks == 0
            ? "本周还没有安排学习块。在「作业」页点「生成计划」，助手会帮你排进空档。"
            : "已完成 \(week.blocksDone) 个，还剩 \(week.blocks - week.blocksDone) 个。"
    }
}

/// This week's minutes studied against the plan, and how many assignments are overdue.
struct WeekTotalsCard: View {
    let week: Progress.Week
    let overdueCount: Int
    let upcomingCount: Int

    var body: some View {
        SectionCard {
            VStack(alignment: .leading, spacing: 0) {
                WeekStat(
                    label: "本周已学习",
                    value: ProgressFormat.minutes(week.minutesDone),
                    detail: "计划 \(ProgressFormat.minutes(week.minutes))")
                Divider().padding(.vertical, 12)
                WeekStat(
                    label: "已逾期的作业",
                    value: String(overdueCount),
                    detail: "未来 7 天到期 \(upcomingCount) 项",
                    isDanger: overdueCount > 0)
            }
        }
    }
}

private struct WeekStat: View {
    let label: String
    let value: String
    let detail: String
    var isDanger = false

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label)
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
            Text(value)
                .font(.title.weight(.semibold))
                .monospacedDigit()
                .foregroundStyle(isDanger ? Palette.destructive : Palette.foreground)
            Text(detail)
                .font(.caption)
                .monospacedDigit()
                .foregroundStyle(Palette.mutedText)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
