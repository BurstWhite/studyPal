#if os(macOS)
import SwiftUI

/// One AI tool's usage: its rate-limit windows, when they were recorded, and token totals.
/// `hint` says why the windows are missing; it is shown where they would be.
struct UsageToolCard<Hint: View>: View {
    let name: String
    let found: Bool
    let tokens: TokenWindows
    let limits: Limits?
    @ViewBuilder let hint: Hint

    var body: some View {
        SectionCard(name) {
            if found {
                VStack(alignment: .leading, spacing: 16) {
                    if let limits {
                        VStack(alignment: .leading, spacing: 12) {
                            LimitBar(label: "5 小时额度", window: limits.fiveHour)
                            LimitBar(label: "1 周额度", window: limits.sevenDay)
                        }
                        Text(recordedNote(limits))
                            .font(.caption)
                            .foregroundStyle(Palette.mutedText)
                    } else {
                        hint
                            .font(.callout)
                            .foregroundStyle(Palette.mutedText)
                    }
                    TokenTable(tokens: tokens)
                }
            } else {
                Text("最近 7 天在这台电脑上没有找到 \(name) 的使用记录。")
                    .font(.callout)
                    .foregroundStyle(Palette.mutedText)
            }
        }
    }

    private func recordedNote(_ limits: Limits) -> String {
        guard let recorded = Dates.parse(limits.capturedAt) else { return "" }
        return "额度数据记录于 \(ProgressFormat.recordedAt(recorded))，之后的用量要等下次使用 \(name) 才会更新。"
    }
}
#endif
