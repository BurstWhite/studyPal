#if os(macOS)
import SwiftUI

/// What turning the Claude Code bridge on would change, shown in full before the user agrees.
struct ClaudeBridgePreview: View {
    let preview: BridgePreview
    let busy: Bool
    let onCancel: () -> Void
    let onAgree: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("开启后会做下面三件事。你现有的状态栏会照常显示：新脚本保存一份数据后，会把同样的输入交给原来的命令。")
            VStack(alignment: .leading, spacing: 6) {
                Text("1. 修改 \(preview.settingsPath) 里的 statusLine").bold()
                Text("修改前（会先整份备份这个文件）：").foregroundStyle(Palette.mutedText)
                code(preview.before)
                Text("修改后：").foregroundStyle(Palette.mutedText)
                code(preview.after)
            }
            VStack(alignment: .leading, spacing: 6) {
                Text("2. 新建脚本 \(preview.scriptPath)").bold()
                code(preview.scriptContent)
            }
            VStack(alignment: .leading, spacing: 6) {
                Text("3. 脚本每次运行时覆盖写入 \(preview.capturePath)").bold()
                Text("内容是 Claude Code 传给状态栏的数据（额度、当前项目目录、会话编号等），只有你的账户可读，不会上传。studyPal 只读取其中的额度。")
                    .foregroundStyle(Palette.mutedText)
            }
            HStack {
                Spacer()
                Button("取消", action: onCancel)
                    .disabled(busy)
                Button("同意并写入", action: onAgree)
                    .keyboardShortcut(.defaultAction)
                    .disabled(busy)
            }
        }
        .font(.callout)
        .fixedSize(horizontal: false, vertical: true)
    }

    private func code(_ text: String) -> some View {
        Text(text)
            .font(.system(.caption, design: .monospaced))
            .textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(10)
            .background(Palette.muted, in: RoundedRectangle(cornerRadius: 8))
    }
}
#endif
