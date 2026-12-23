#if os(macOS)
import SwiftUI

/// Token use over the last five hours, today and the last seven days.
/// Input counts cache writes too, as the old panel did.
struct TokenTable: View {
    let tokens: TokenWindows

    var body: some View {
        Grid(alignment: .trailing, horizontalSpacing: 12, verticalSpacing: 8) {
            GridRow {
                Text("Token 用量")
                    .gridColumnAlignment(.leading)
                Text("合计")
                Text("输入")
                Text("输出")
                Text("缓存读取")
                Text("请求数")
            }
            .font(.caption)
            .foregroundStyle(Palette.mutedText)
            row("最近 5 小时", tokens.last5h)
            row("今天", tokens.today)
            row("最近 7 天", tokens.last7d)
        }
        .font(.callout)
        .monospacedDigit()
    }

    private func row(_ label: String, _ totals: Totals) -> some View {
        GridRow {
            Text(label)
                .gridColumnAlignment(.leading)
            Text(ProgressFormat.tokens(totals.total))
                .fontWeight(.medium)
                .help(totals.total.formatted())
            Text(ProgressFormat.tokens(totals.input + totals.cacheWrite))
            Text(ProgressFormat.tokens(totals.output))
            Text(ProgressFormat.tokens(totals.cacheRead))
            Text(totals.requests.formatted())
        }
    }
}
#endif
