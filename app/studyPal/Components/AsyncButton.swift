import SwiftUI

/// A button for an action that takes time. It shows progress while the action
/// runs, disables itself so it cannot run twice, and shows the error if it fails.
struct AsyncButton: View {
    let title: String
    var systemImage: String?
    var role: ButtonRole?
    let action: @MainActor () async throws -> Void

    @State private var running = false
    @State private var failure: String?

    init(
        _ title: String,
        systemImage: String? = nil,
        role: ButtonRole? = nil,
        action: @escaping @MainActor () async throws -> Void
    ) {
        self.title = title
        self.systemImage = systemImage
        self.role = role
        self.action = action
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button(role: role) {
                Task { await run() }
            } label: {
                HStack(spacing: 6) {
                    if running {
                        ProgressView().controlSize(.small)
                    } else if let systemImage {
                        Image(systemName: systemImage)
                    }
                    Text(title)
                }
            }
            .disabled(running)

            if let failure {
                Text(failure)
                    .font(.callout)
                    .foregroundStyle(Palette.destructive)
            }
        }
    }

    private func run() async {
        running = true
        failure = nil
        defer { running = false }
        do {
            try await action()
        } catch {
            failure = error.localizedDescription
        }
    }
}
