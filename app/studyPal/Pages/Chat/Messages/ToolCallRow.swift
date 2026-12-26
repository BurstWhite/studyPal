import SwiftUI

/// A tool call in the conversation: its label and details, and where it stands.
/// A write waiting for approval shows 确认 and 拒绝.
struct ToolCallRow: View {
    let tool: LiveTool
    let onDecide: (Bool) -> Void

    var body: some View {
        let summary = ToolSummary(name: tool.name, input: tool.input)
        let failed = tool.result?.ok == false && !tool.isDeclined
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Image(systemName: "wrench.and.screwdriver")
                    .foregroundStyle(Palette.jade)
                    .accessibilityHidden(true)
                Text(summary.label)
                    .font(.callout.weight(.medium))
                Spacer(minLength: 8)
                ToolCallStatus(tool: tool)
            }
            ForEach(summary.lines.indices, id: \.self) { index in
                Text(summary.lines[index])
                    .font(.caption)
                    .foregroundStyle(Palette.mutedText)
            }
            if failed, let content = tool.result?.content, !content.isEmpty {
                Text(content)
                    .font(.caption)
                    .foregroundStyle(Palette.destructive)
            }
            if tool.awaiting {
                HStack(spacing: 10) {
                    Button("确认") { onDecide(true) }
                        .buttonStyle(.borderedProminent)
                    Button("拒绝") { onDecide(false) }
                        .buttonStyle(.bordered)
                }
                .controlSize(.regular)
                .padding(.top, 2)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(tool.awaiting ? Palette.jadeSoft : Palette.card, in: RoundedRectangle(cornerRadius: 12))
        .overlay {
            RoundedRectangle(cornerRadius: 12)
                .strokeBorder(tool.awaiting ? Palette.jade.opacity(0.5) : Palette.border)
        }
    }
}

/// The right-hand end of a tool row: waiting, running, declined, failed or done.
struct ToolCallStatus: View {
    let tool: LiveTool

    var body: some View {
        if tool.awaiting {
            Text("等待你确认")
                .font(.caption)
                .foregroundStyle(Palette.jade)
        } else if tool.result == nil {
            ProgressView()
                .controlSize(.small)
                .accessibilityLabel("执行中")
        } else if tool.isDeclined {
            Text("已拒绝")
                .font(.caption)
                .foregroundStyle(Palette.mutedText)
        } else if tool.result?.ok == false {
            Text("未成功")
                .font(.caption)
                .foregroundStyle(Palette.destructive)
        } else {
            Image(systemName: "checkmark")
                .foregroundStyle(Palette.jade)
                .accessibilityLabel("完成")
        }
    }
}
