#if os(macOS)
import SwiftUI

extension View {
    /// Highlights a row of a sidebar list while the pointer is over it: the shape of the
    /// system's selection, in a light tint of jade. A selected row keeps the system's look.
    func sidebarHover(isSelected: Bool) -> some View {
        modifier(SidebarHover(isSelected: isSelected))
    }
}

private struct SidebarHover: ViewModifier {
    let isSelected: Bool
    @State private var hovering = false

    func body(content: Content) -> some View {
        content
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
            // The highlight is wider than the row's content, and all of it responds.
            .contentShape(Rectangle().inset(by: -8))
            .onHover { hovering = $0 }
            .listRowBackground(
                RoundedRectangle(cornerRadius: 8)
                    .fill(Palette.jade.opacity(hovering && !isSelected ? 0.08 : 0))
                    .padding(.horizontal, 10)
                    .animation(.easeOut(duration: 0.12), value: hovering))
    }
}
#endif
