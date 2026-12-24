#if os(macOS)
import Foundation
import Testing
@testable import studyPal

struct PageCommandsTests {
    @Test func aPageThatIsGoneLeavesTheMenuToTheNextOne() {
        let commands = PageCommands()
        let (calendar, deadlines) = (UUID(), UUID())
        commands.offer(PageMenu(newItem: "添加日程", hasWeeks: true), from: calendar)
        // The next page can appear before the last one has disappeared.
        commands.offer(PageMenu(newItem: "添加作业"), from: deadlines)
        commands.withdraw(calendar)
        #expect(commands.menu == PageMenu(newItem: "添加作业"))
        commands.withdraw(deadlines)
        #expect(commands.menu == PageMenu())
        #expect(commands.menu.newItem == nil && !commands.menu.hasWeeks)
    }

    @Test func theSameCommandTwiceIsTwoRequests() {
        let commands = PageCommands()
        commands.send(.nextWeek)
        let first = commands.requestNumber
        commands.send(.nextWeek)
        #expect(commands.requestNumber != first)
        #expect(commands.requested == .nextWeek)
    }
}
#endif
