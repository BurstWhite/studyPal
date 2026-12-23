import SwiftUI

/// An assistant's reply, rendered as Markdown. Blocks are identified by their
/// position and compared by value, so while a reply streams in, only the block
/// that changed is laid out again.
struct MarkdownView: View, Equatable {
    let source: String

    var body: some View {
        let blocks = MarkdownBlocks.parse(source)
        VStack(alignment: .leading, spacing: 10) {
            ForEach(blocks.indices, id: \.self) { index in
                MarkdownBlockView(block: blocks[index]).equatable()
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .textSelection(.enabled)
    }
}

/// One block of a reply.
struct MarkdownBlockView: View, Equatable {
    let block: MarkdownBlock

    var body: some View {
        switch block {
        case .heading(let level, let text):
            Text(MarkdownInline.attributed(text))
                .font(level <= 2 ? .title3.weight(.semibold) : .headline)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.top, 4)
        case .paragraph(let text):
            Text(MarkdownInline.attributed(text))
                .frame(maxWidth: .infinity, alignment: .leading)
        case .list(let items):
            MarkdownListView(items: items)
        case .quote(let text):
            HStack(alignment: .top, spacing: 10) {
                RoundedRectangle(cornerRadius: 1.5)
                    .fill(Palette.border)
                    .frame(width: 3)
                Text(MarkdownInline.attributed(text))
                    .foregroundStyle(Palette.mutedText)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        case .code(let code):
            MarkdownCodeView(code: code)
        case .table(let rows):
            MarkdownTableView(rows: rows)
        case .rule:
            Divider()
                .padding(.vertical, 4)
        }
    }
}

/// Bulleted and numbered items, indented by their depth.
struct MarkdownListView: View {
    let items: [MarkdownListItem]

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            ForEach(items.indices, id: \.self) { index in
                let item = items[index]
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(item.number.map { "\($0)." } ?? "•")
                        .foregroundStyle(Palette.mutedText)
                        .frame(minWidth: 22, alignment: .trailing)
                    Text(MarkdownInline.attributed(item.text))
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.leading, CGFloat(item.depth) * 22)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
