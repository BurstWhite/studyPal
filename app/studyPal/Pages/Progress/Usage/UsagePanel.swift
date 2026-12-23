#if os(macOS)
import SwiftUI

/// AI 工具用量: Claude Code and Codex token use and rate limits, read from the logs
/// they keep on this Mac. It loads on its own, and keeps the last figures while it reloads.
struct UsagePanel: View {
    @Environment(AppModel.self) private var model
    @State private var usage = Query<UsageReport>()
    @State private var attempt = 0

    private let columns = [GridItem(.adaptive(minimum: 380), spacing: 16, alignment: .top)]

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("AI 工具用量")
                .font(.title3.weight(.semibold))
            if let error = usage.error {
                InlineError(message: "无法读取用量：\(error)") { attempt += 1 }
            }
            if let report = usage.value {
                LazyVGrid(columns: columns, alignment: .leading, spacing: 16) {
                    UsageToolCard(name: "Claude Code", found: report.claude.found, tokens: report.claude.tokens,
                                  limits: report.claude.limits) {
                        claudeHint(report.claude.bridge)
                    }
                    UsageToolCard(name: "Codex", found: report.codex.found, tokens: report.codex.tokens,
                                  limits: report.codex.limits) {
                        Text("当前周期内还没有额度记录，用一次 Codex 之后会出现。")
                    }
                }
                Text("数据来自这两个工具保存在本机的日志，只读取、不上传。\"输入\"包含写入缓存的部分。")
                    .font(.caption)
                    .foregroundStyle(Palette.mutedText)
            } else if usage.error == nil {
                LoadingView()
                    .frame(maxWidth: .infinity, minHeight: 120)
            }
        }
        .task(id: ReloadKey(revision: model.revision, attempt: attempt)) {
            await usage.load("/api/usage", from: model.core)
        }
    }

    /// Why Claude Code's rate limits are missing: the status line bridge is either on and waiting, or off.
    @ViewBuilder
    private func claudeHint(_ bridge: BridgeStatus) -> some View {
        if bridge.installed {
            Text("已开启额度显示，等 Claude Code 下一次回复后这里会出现数据。")
        } else {
            VStack(alignment: .leading, spacing: 6) {
                Text("5 小时 / 1 周额度需要先在设置里开启（会修改 Claude Code 的状态栏设置，开启前可以查看具体改动）。")
                SettingsLink {
                    Text("打开设置")
                }
                .buttonStyle(.link)
            }
        }
    }
}
#endif
