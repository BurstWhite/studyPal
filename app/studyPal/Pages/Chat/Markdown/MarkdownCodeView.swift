import SwiftUI

/// A code block: its lines scroll sideways, and a button copies them.
struct MarkdownCodeView: View {
    let code: String
    @State private var copied = false

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            Text(code)
                .font(.system(.callout, design: .monospaced))
                .fixedSize(horizontal: true, vertical: false)
                .padding(12)
        }
        .padding(.trailing, buttonSize)
        .frame(maxWidth: .infinity, alignment: .leading)
        .frame(minHeight: buttonSize)
        .overlay(alignment: .topTrailing) { copyButton }
        .background(Palette.muted, in: RoundedRectangle(cornerRadius: 10))
        .task(id: copied) {
            guard copied else { return }
            try? await Task.sleep(for: .seconds(1.5))
            copied = false
        }
    }

    private var copyButton: some View {
        Button {
            Clipboard.copy(code)
            copied = true
        } label: {
            Image(systemName: copied ? "checkmark" : "doc.on.doc")
                .frame(width: buttonSize, height: buttonSize)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .foregroundStyle(Palette.mutedText)
        .help("复制代码")
        .accessibilityLabel(copied ? "已复制" : "复制代码")
    }

    private var buttonSize: CGFloat {
        BuildFlavor.isMac ? 36 : 44
    }
}

/// A table with its columns aligned; the header row is bold. Wide tables scroll sideways.
struct MarkdownTableView: View {
    let rows: [[String]]

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            Grid(alignment: .leading, horizontalSpacing: 18, verticalSpacing: 8) {
                ForEach(rows.indices, id: \.self) { row in
                    GridRow {
                        ForEach(rows[row].indices, id: \.self) { column in
                            Text(MarkdownInline.attributed(rows[row][column]))
                                .fontWeight(row == 0 ? .semibold : .regular)
                        }
                    }
                }
            }
            .padding(12)
        }
        .overlay(RoundedRectangle(cornerRadius: 10).stroke(Palette.border))
    }
}
