import SwiftUI

/// The message box at the foot of a conversation: the field, and below it the
/// model menu on the left and the send button on the right. While a reply
/// streams, the stop button takes the place of the send button.
struct ComposerBox<Footer: View>: View {
    @Binding var draft: String
    let running: Bool
    let onSend: () -> Void
    let onStop: () -> Void
    let menu: Footer

    private var canSend: Bool {
        !running && !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ComposerField(text: $draft, onSend: send)
            HStack(spacing: 8) {
                menu
                Spacer(minLength: 8)
                if running {
                    Button(action: onStop) {
                        Image(systemName: "stop.circle.fill")
                            .font(.title2)
                            .frame(minWidth: buttonSize, minHeight: buttonSize)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(Palette.foreground)
                    .accessibilityLabel("停止")
                } else {
                    Button(action: send) {
                        Image(systemName: "arrow.up.circle.fill")
                            .font(.title2)
                            .frame(minWidth: buttonSize, minHeight: buttonSize)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(canSend ? Palette.jade : Palette.mutedText)
                    .disabled(!canSend)
                    .accessibilityLabel("发送")
                }
            }
        }
        .padding(12)
        .background(Palette.card, in: RoundedRectangle(cornerRadius: 16))
        .overlay(RoundedRectangle(cornerRadius: 16).strokeBorder(Palette.border))
    }

    private var buttonSize: CGFloat {
        BuildFlavor.isMac ? 28 : 44
    }

    private func send() {
        guard canSend else { return }
        onSend()
    }
}
