import SwiftUI

/// A model change waiting for the user's answer, and whether the conversation
/// so far can be handed to the new model.
struct PendingSwitch: Equatable {
    let choice: ModelChoice
    let canKeep: Bool
}

/// The explanation of a model change that would lose or keep the conversation.
enum SwitchExplanation {
    static func text(canKeep: Bool) -> String {
        #if os(macOS)
        canKeep
            ? "建议重置上下文：会开一个新对话让新模型从头开始，这段对话仍保留在左侧列表里。也可以把现有上下文交给新模型继续，但前面的回复是别的模型写的，效果可能不稳定。"
            : "这个模型使用另一种消息格式，读不了这段对话的上下文，只能重置：会开一个新对话，这段对话仍保留在左侧列表里。"
        #else
        canKeep
            ? "建议重置上下文：会开一个新对话让新模型从头开始，这段对话仍会保留。也可以把现有上下文交给新模型继续，但效果可能不稳定。"
            : "这个模型使用另一种消息格式，读不了这段对话的上下文，只能开一个新对话。这段对话仍会保留。"
        #endif
    }
}

#if os(macOS)
/// The question shown above the message box on the Mac, before a model change
/// that has a conversation behind it.
struct SwitchPrompt: View {
    let from: String?
    let pending: PendingSwitch
    let onReset: () -> Void
    let onKeep: () -> Void
    let onCancel: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("切换到 \(pending.choice.model)\(from.map { "（当前是 \($0)）" } ?? "")")
                .font(.headline)
            Text(SwitchExplanation.text(canKeep: pending.canKeep))
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
            HStack(spacing: 8) {
                Button("重置上下文并切换", action: onReset)
                    .buttonStyle(.borderedProminent)
                if pending.canKeep {
                    Button("保留上下文切换", action: onKeep)
                        .buttonStyle(.bordered)
                }
                Button("取消", action: onCancel)
                    .buttonStyle(.plain)
            }
            .controlSize(.small)
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Palette.jadeSoft, in: RoundedRectangle(cornerRadius: 12))
        .accessibilityElement(children: .contain)
        .accessibilityLabel("切换模型")
    }
}
#endif
