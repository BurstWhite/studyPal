#if os(macOS)
import SwiftUI

/// Menu commands of the Mac app: 检查更新 after 关于, the page's new item in the File menu,
/// the 日程 menu, and ⌘1 to ⌘5 to switch between the sidebar pages.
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
        CommandGroup(replacing: .newItem) {
            NewItemCommand(page: model.pageCommands)
        }
        CommandMenu("日程") {
            CalendarCommands(page: model.pageCommands)
        }
        CommandMenu("前往") {
            ForEach(Array(AppSection.macSections.enumerated()), id: \.element) { index, section in
                Button(section.title) { model.open(section) }
                    .keyboardShortcut(KeyEquivalent(Character(String(index + 1))), modifiers: .command)
            }
        }
    }
}

// These are views because a view follows the page's changes; the commands above are built once.

/// Adds what the page in front holds. Elsewhere it stays, disabled, so that the menu keeps its shape.
private struct NewItemCommand: View {
    let page: PageCommands

    var body: some View {
        Button(page.menu.newItem ?? "添加") { page.send(.newItem) }
            .keyboardShortcut("n", modifiers: .command)
            .disabled(page.menu.newItem == nil || !page.menu.canAddItem)
    }
}

private struct CalendarCommands: View {
    let page: PageCommands

    var body: some View {
        Group {
            Button("上一周") { page.send(.previousWeek) }
                .keyboardShortcut(.leftArrow, modifiers: .command)
            Button("今天") { page.send(.today) }
                .keyboardShortcut("t", modifiers: .command)
            Button("下一周") { page.send(.nextWeek) }
                .keyboardShortcut(.rightArrow, modifiers: .command)
            Divider()
            Button("清除日程…") { page.send(.clearEvents) }
        }
        .disabled(!page.menu.hasWeeks)
    }
}
#endif
