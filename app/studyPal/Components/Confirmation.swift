import SwiftUI

extension View {
    /// Asks before an action the user cannot easily undo: an alert with a
    /// cancel button and one button that performs the action.
    func confirmation(
        _ title: String,
        isPresented: Binding<Bool>,
        message: String? = nil,
        confirmTitle: String,
        role: ButtonRole? = .destructive,
        perform: @escaping @MainActor () -> Void
    ) -> some View {
        alert(title, isPresented: isPresented) {
            Button("取消", role: .cancel) {}
            Button(confirmTitle, role: role, action: perform)
        } message: {
            if let message { Text(message) }
        }
    }
}
