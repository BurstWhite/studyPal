import SwiftUI

extension View {
    /// Keeps a field from correcting or capitalising what is typed, for keys, addresses and codes.
    func plainInput() -> some View {
        #if os(iOS)
        self.textInputAutocapitalization(.never).autocorrectionDisabled()
        #else
        self.autocorrectionDisabled()
        #endif
    }
}
