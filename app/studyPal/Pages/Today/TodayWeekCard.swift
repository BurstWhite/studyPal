import SwiftUI

/// The week's study progress: how many study blocks are done, as a ring.
struct TodayWeekCard: View {
    /// The current week; nil until the progress has loaded.
    let week: Progress.Week?
    let onShowProgress: () -> Void

    var body: some View {
        SectionCard("本周学习", accessory: {
            Button("查看进度", action: onShowProgress)
                .buttonStyle(.borderless)
                .font(.callout)
        }) {
            VStack(spacing: 12) {
                Ring(done: week?.blocksDone ?? 0, total: week?.blocks ?? 0, label: "本周学习块", size: 132) {
                    VStack(spacing: 4) {
                        Text("\(week?.blocksDone ?? 0)/\(week?.blocks ?? 0)")
                            .font(.title.weight(.semibold))
                            .monospacedDigit()
                            .foregroundStyle(Palette.foreground)
                        Text("学习块已完成")
                            .font(.caption)
                            .foregroundStyle(Palette.mutedText)
                    }
                }
                if let week, week.blocks == 0 {
                    Text("本周还没有安排学习块。")
                        .font(.callout)
                        .foregroundStyle(Palette.mutedText)
                        .multilineTextAlignment(.center)
                }
            }
            .frame(maxWidth: .infinity)
        }
    }
}
