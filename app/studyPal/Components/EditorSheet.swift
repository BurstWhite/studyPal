import SwiftUI

extension View {
    /// Titles an editor sheet, and sizes it the way the platform expects: a fixed
    /// width on the Mac, an inline title on the iPhone.
    @ViewBuilder
    func editorSheet(_ title: String) -> some View {
        #if os(macOS)
        navigationTitle(title).frame(width: 460)
        #else
        navigationTitle(title).navigationBarTitleDisplayMode(.inline)
        #endif
    }
}
