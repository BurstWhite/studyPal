#if os(macOS)
import SwiftUI

/// The Claude Code section: the optional status line bridge that shows Claude Code's
/// 5-hour and 7-day limits. Turning it on edits Claude Code's settings, so the changes
/// are shown in full first and need an explicit consent.
struct ClaudeBridgeSection: View {
    @Environment(AppModel.self) private var model
    let usage: Query<UsageReport>

    @State private var preview: BridgePreview?
    @State private var busy = false
    @State private var problem: String?
    @State private var notice: String?

    var body: some View {
        Section {
            if let bridge = usage.value?.claude.bridge {
                Text(bridge.installed ? "已开启" : "未开启")
                if bridge.installed {
                    Button("关闭并恢复原设置") {
                        run {
                            let _: Acknowledgement = try await model.core.delete("/api/usage/claude-bridge")
                            notice = "已关闭，状态栏设置已恢复原样。"
                        }
                    }
                    .disabled(busy)
                } else if let preview {
                    ClaudeBridgePreview(
                        preview: preview,
                        busy: busy,
                        onCancel: { self.preview = nil },
                        onAgree: { install() })
                } else {
                    Button("查看将要做的修改") { showPreview() }
                        .disabled(busy)
                }
            } else if let error = usage.error {
                Text("无法读取状态：\(error)").foregroundStyle(Palette.destructive)
            } else {
                HStack {
                    Spacer()
                    ProgressView()
                    Spacer()
                }
            }
            if let notice {
                Text(notice)
                    .foregroundStyle(Palette.mutedText)
                    .textSelection(.enabled)
            }
            if let problem {
                Text(problem).foregroundStyle(Palette.destructive)
            }
        } header: {
            Text("Claude Code 额度显示")
        } footer: {
            Text("Token 用量和 Codex 的额度不需要任何设置，「进度」页直接显示。Claude Code 的 5 小时 / 1 周额度只提供给它的状态栏命令，所以要显示它，需要修改 Claude Code 的状态栏设置。这是可选的。")
        }
    }

    private func showPreview() {
        run {
            let found: BridgePreview = try await model.core.get("/api/usage/claude-bridge/preview")
            preview = found
        }
    }

    private func install() {
        run {
            let result: BridgeInstall = try await model.core.post(
                "/api/usage/claude-bridge",
                body: BridgeConsent(consent: true))
            preview = nil
            notice = result.backup.map { "已开启。原设置文件备份在 \($0)" } ?? "已开启。"
        }
    }

    /// Runs one step of the bridge, one at a time. The usage page is reloaded afterwards, as the status changed.
    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        problem = nil
        notice = nil
        Task {
            do {
                try await action()
            } catch {
                problem = error.localizedDescription
            }
            model.changed()
            busy = false
        }
    }
}
#endif
