#if os(macOS)
import SwiftUI

extension View {
    /// Shows the update offer as a sheet, and the result of a manual check as an alert.
    func updatePrompt() -> some View {
        modifier(UpdatePresenter())
    }
}

/// Presents what the updater has to say, over the window that carries it.
private struct UpdatePresenter: ViewModifier {
    @Environment(Updater.self) private var updater

    func body(content: Content) -> some View {
        content
            .sheet(isPresented: Binding(get: { updater.offer != nil }, set: { if !$0 { updater.dismissOffer() } })) {
                UpdateSheet()
            }
            .alert("检查更新", isPresented: Binding(get: { updater.report != nil }, set: { if !$0 { updater.dismissReport() } })) {
                Button("好") {}
            } message: {
                Text(updater.report ?? "")
            }
    }
}

/// The offer: the version and its notes, 更新并重启 or 稍后, and the progress of an install.
private struct UpdateSheet: View {
    @Environment(Updater.self) private var updater

    var body: some View {
        if let offer = updater.offer {
            VStack(alignment: .leading, spacing: 16) {
                Text("发现新版本").font(.headline)
                Text(UpdateText.prompt(offer))
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
                if let failure = updater.failure {
                    Text(failure).foregroundStyle(Palette.destructive)
                }
                HStack(spacing: 10) {
                    if updater.phase != .idle {
                        ProgressView().controlSize(.small)
                        Text(updater.phase == .relaunching ? "正在重新打开…" : "正在更新，请稍候…")
                            .foregroundStyle(Palette.mutedText)
                    }
                    Spacer()
                    Button("稍后") { updater.dismissOffer() }
                        .disabled(updater.phase != .idle)
                    Button("更新并重启") { Task { await updater.install() } }
                        .keyboardShortcut(.defaultAction)
                        .disabled(updater.phase != .idle)
                }
            }
            .padding(20)
            .frame(width: 420)
            .interactiveDismissDisabled(updater.phase != .idle)
        }
    }
}
#endif
