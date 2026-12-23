#if os(macOS)
import SwiftUI

/// Menu commands of the Mac app: 检查更新 after 关于, and ⌘1 to ⌘5 to switch between the sidebar pages.
struct AppCommands: Commands {
    let model: AppModel
    let updater: Updater

    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(after: .appInfo) {
            Button("检查更新…") {
                // The result is shown over the main window.
                openWindow(id: "main")
                Task { await updater.checkNow() }
            }
        }
        CommandMenu("前往") {
            ForEach(Array(AppSection.macSections.enumerated()), id: \.element) { index, section in
                Button(section.title) { model.open(section) }
                    .keyboardShortcut(KeyEquivalent(Character(String(index + 1))), modifiers: .command)
            }
        }
    }
}
#endif
