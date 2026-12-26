import SwiftUI

/// The scrolling column that pages made of cards sit in.
struct PageScroll<Content: View>: View {
    @ViewBuilder let content: Content

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) { content }
                .frame(maxWidth: 1100, alignment: .leading)
                .padding(margin)
                .frame(maxWidth: .infinity)
        }
        .background(Palette.background)
    }

    private var margin: CGFloat { BuildFlavor.isMac ? 24 : 16 }
}

/// What an empty list inside a card says, and usually what to do about it.
struct EmptyNote: View {
    let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        Text(text)
            .font(.callout)
            .foregroundStyle(Palette.mutedText)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14)
            .overlay {
                RoundedRectangle(cornerRadius: 10)
                    .strokeBorder(Palette.border, style: StrokeStyle(lineWidth: 1, dash: [4, 3]))
            }
    }
}

extension View {
    /// The colour behind every page, also in place of a list's own.
    func pageBackground() -> some View {
        scrollContentBackground(.hidden)
            .background(Palette.background)
    }
}
