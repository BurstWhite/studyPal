#if os(macOS)
import SwiftUI

/// What the page in front offers the menu bar.
struct PageMenu: Equatable {
    /// The title of the page's new item, e.g. 添加作业.
    var newItem: String?
    var canAddItem = true
    /// Whether the page shows the calendar's weeks.
    var hasWeeks = false
}

enum PageCommand: Equatable {
    case newItem, previousWeek, today, nextWeek, clearEvents
}

/// Connects the menu bar with the page in front: the page says what it offers, the menu
/// bar sends the command that was chosen. The app has one main window, so there is one page.
@Observable
final class PageCommands {
    private struct Request: Equatable {
        let number: Int
        let command: PageCommand
    }

    private(set) var menu = PageMenu()
    private var owner: UUID?
    private var request: Request?

    /// A page that is gone must not take the menu from the one that replaced it, hence the owner.
    func offer(_ menu: PageMenu, from page: UUID) {
        owner = page
        self.menu = menu
    }

    func withdraw(_ page: UUID) {
        guard owner == page else { return }
        owner = nil
        menu = PageMenu()
    }

    func send(_ command: PageCommand) {
        request = Request(number: (request?.number ?? 0) + 1, command: command)
    }

    /// Changes with every command sent.
    var requestNumber: Int { request?.number ?? 0 }
    var requested: PageCommand? { request?.command }
}

extension View {
    /// Offers `menu` in the menu bar while this page is in front, and performs what is chosen there.
    func pageMenu(_ menu: PageMenu, perform: @escaping (PageCommand) -> Void) -> some View {
        modifier(PageMenuModifier(menu: menu, perform: perform))
    }
}

private struct PageMenuModifier: ViewModifier {
    let menu: PageMenu
    let perform: (PageCommand) -> Void

    @Environment(AppModel.self) private var model
    @Environment(\.controlActiveState) private var windowState
    @State private var page = UUID()

    /// While a sheet or the settings window has the keyboard the page offers nothing, so that
    /// ⌘← moves the cursor in a text field there and not the calendar.
    private var offered: PageMenu {
        windowState == .key ? menu : PageMenu()
    }

    func body(content: Content) -> some View {
        content
            .onChange(of: offered, initial: true) { _, offered in
                model.pageCommands.offer(offered, from: page)
            }
            .onChange(of: model.pageCommands.requestNumber) {
                if let command = model.pageCommands.requested { perform(command) }
            }
            .onDisappear { model.pageCommands.withdraw(page) }
    }
}
#endif
