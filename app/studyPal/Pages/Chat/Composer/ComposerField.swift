import SwiftUI

/// The field a message is typed in. On the Mac Return sends; on the iPhone Return
/// makes a new line, and the send button sends.
struct ComposerField: View {
    @Binding var text: String
    let onSend: () -> Void

    var body: some View {
        #if os(macOS)
        ComposerTextView(text: $text, onSend: onSend)
            .overlay(alignment: .topLeading) {
                if text.isEmpty {
                    Text("输入消息，Enter 发送，Shift + Enter 换行")
                        .font(.system(size: 14))
                        .foregroundStyle(Palette.mutedText)
                        .allowsHitTesting(false)
                }
            }
        #else
        TextField("输入消息", text: $text, axis: .vertical)
            .lineLimit(1...6)
            .font(.body)
            .textFieldStyle(.plain)
        #endif
    }
}
