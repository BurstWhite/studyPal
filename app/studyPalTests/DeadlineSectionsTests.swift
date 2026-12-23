import Foundation
import Testing
@testable import studyPal

struct DeadlineSectionsTests {
    private let now = Dates.parse("2026-11-18T12:00:00+08:00")!

    private func item(_ id: Int, _ title: String, due: String?, status: AssignmentStatus = .open,
                      source: String = "courses", url: String? = nil) -> Assignment {
        Assignment(id: id, source: source, course: "数据结构", title: title, dueAt: due, status: status,
                   url: url, kind: nil, description: nil, attachments: [])
    }

    private var sample: [Assignment] {
        [
            item(1, "late", due: "2026-11-17T23:59:00+08:00"),
            item(2, "soon", due: "2026-11-20T23:59:00+08:00"),
            item(3, "later", due: "2026-12-20T23:59:00+08:00", url: "https://courses.zju.edu.cn/x"),
            item(4, "none", due: nil, source: "manual"),
            item(5, "finished", due: "2026-11-19T23:59:00+08:00", status: .done),
            item(6, "skipped", due: nil, status: .dismissed),
        ]
    }

    @Test func openFilterListsGroupsInOrderAndDropsEmptyOnes() {
        let lists = Deadlines.Lists(sample, now: now)
        let sections = DeadlineFilter.open.sections(lists, query: "")
        #expect(sections.map(\.title) == ["已截止", "7 天内到期", "之后", "没有截止时间"])
        #expect(sections.map { $0.items.map(\.title) } == [["late"], ["soon"], ["later"], ["none"]])
        #expect(sections.first?.isOverdue == true)
        #expect(sections.dropFirst().allSatisfy { !$0.isOverdue })
    }

    @Test func weekDoneAndDismissedFiltersListTheirOwnItems() {
        let lists = Deadlines.Lists(sample, now: now)
        #expect(DeadlineFilter.week.sections(lists, query: "").map { $0.items.map(\.title) } == [["late", "soon"]])
        #expect(DeadlineFilter.done.sections(lists, query: "").map { $0.items.map(\.title) } == [["finished"]])
        #expect(DeadlineFilter.dismissed.sections(lists, query: "").map { $0.items.map(\.title) } == [["skipped"]])
    }

    @Test func searchNarrowsEverySectionAndHidesTheEmptyOnes() {
        let lists = Deadlines.Lists(sample, now: now)
        let sections = DeadlineFilter.open.sections(lists, query: "SOON")
        #expect(sections.map(\.title) == ["7 天内到期"])
        #expect(DeadlineFilter.open.sections(lists, query: "物理").isEmpty)
    }

    @Test func countsMatchTheFiltersBeforeSearch() {
        let lists = Deadlines.Lists(sample, now: now)
        #expect(DeadlineFilter.open.count(in: lists) == 4)
        #expect(DeadlineFilter.week.count(in: lists) == 2)
        #expect(DeadlineFilter.done.count(in: lists) == 1)
        #expect(DeadlineFilter.dismissed.count(in: lists) == 1)
    }

    @Test func commandsDependOnStatusAndOrigin() {
        #expect(DeadlineCommand.available(for: item(1, "a", due: nil)) == [.complete, .plan, .ignore])
        #expect(DeadlineCommand.available(for: item(1, "a", due: nil, source: "manual")) == [.complete, .plan, .delete])
        #expect(DeadlineCommand.available(for: item(1, "a", due: nil, status: .done)) == [.reopen])
        #expect(DeadlineCommand.available(for: item(1, "a", due: nil, status: .dismissed)) == [.restore])
        #expect(DeadlineCommand.available(for: item(1, "a", due: nil, status: .other("x"))) == [])
        #expect(DeadlineCommand.available(for: item(1, "a", due: nil, url: "https://zju.edu.cn/a"))
            == [.complete, .plan, .ignore, .openPlatform])
        #expect(DeadlineCommand.available(for: item(1, "a", due: nil, status: .done, source: "manual"))
            == [.reopen, .delete])
    }

    @Test func listLineNamesTheCourseAndDeadline() {
        #expect(Deadlines.listLine(item(1, "a", due: "2026-11-10T09:00:00+08:00")) == "数据结构 · 11/10周二 09:00 截止")
        #expect(Deadlines.listLine(item(1, "a", due: nil)) == "数据结构 · 没有截止时间")
    }
}
