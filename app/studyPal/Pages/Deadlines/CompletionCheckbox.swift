import SwiftUI

/// The checkbox that marks an assignment or a study block done. While its change
/// is being saved it shows a spinner in the same place, so nothing moves.
struct CompletionCheckbox: View {
    let title: String
    let isDone: Bool
    var busy = false
    let onChange: (Bool) -> Void

    var body: some View {
        Group {
            if busy {
                ProgressView()
                    .controlSize(.small)
            } else {
                #if os(macOS)
                Toggle(isOn: Binding(get: { isDone }, set: { onChange($0) })) {
                    Text("\(title) 已完成")
                }
                .toggleStyle(.checkbox)
                .labelsHidden()
                #else
                Button {
                    onChange(!isDone)
                } label: {
                    Image(systemName: isDone ? "checkmark.circle.fill" : "circle")
                        .font(.title2)
                        .foregroundStyle(Palette.jade)
                }
                .buttonStyle(.borderless)
                .accessibilityLabel("\(title) 已完成")
                .accessibilityValue(isDone ? "已勾选" : "未勾选")
                #endif
            }
        }
        #if os(macOS)
        .frame(width: 20, height: 20)
        #else
        .frame(width: 44, height: 44)
        #endif
    }
}
