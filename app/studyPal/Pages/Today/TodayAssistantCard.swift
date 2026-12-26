import SwiftUI

/// Hands tonight's free time to the assistant, which proposes study blocks the user confirms.
struct TodayAssistantCard: View {
    let onAsk: () -> Void

    var body: some View {
        SectionCard("让助手安排", systemImage: "sparkles") {
            Text("助手会看你今天剩下的课程和没完成的作业，把今晚的空档排成学习块，等你确认后再写进日程。")
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
                .fixedSize(horizontal: false, vertical: true)
            Button(action: onAsk) {
                Text("帮我安排今晚").frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
        }
    }
}
