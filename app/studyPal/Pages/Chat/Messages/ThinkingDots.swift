import SwiftUI

/// Three pulsing dots, shown from sending a message until the first words arrive.
struct ThinkingDots: View {
    var body: some View {
        PhaseAnimator([false, true]) { bright in
            HStack(spacing: 5) {
                ForEach(0..<3, id: \.self) { _ in
                    Circle()
                        .frame(width: 7, height: 7)
                        .opacity(bright ? 1 : 0.3)
                }
            }
        } animation: { _ in
            .easeInOut(duration: 0.6)
        }
        .foregroundStyle(Palette.mutedText)
        .padding(.vertical, 6)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("正在回复")
    }
}
