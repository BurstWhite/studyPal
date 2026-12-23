import SwiftUI

/// Puts its parts side by side, or one under the other at the accessibility text
/// sizes, where a phone is too narrow for them.
struct AdaptiveRow<Content: View>: View {
    @Environment(\.dynamicTypeSize) private var textSize
    @ViewBuilder let content: Content

    var body: some View {
        let layout = textSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 6))
            : AnyLayout(HStackLayout(alignment: .center, spacing: 12))
        layout { content }
    }
}

extension View {
    /// Limits the lines of text, except at the accessibility text sizes, where
    /// too little of it would be left.
    func compactLineLimit(_ lines: Int) -> some View {
        modifier(CompactLineLimit(lines: lines))
    }
}

private struct CompactLineLimit: ViewModifier {
    @Environment(\.dynamicTypeSize) private var textSize
    let lines: Int

    func body(content: Content) -> some View {
        content.lineLimit(textSize.isAccessibilitySize ? nil : lines)
    }
}
