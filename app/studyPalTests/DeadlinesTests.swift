import Foundation
import Testing
@testable import studyPal

struct DeadlinesTests {
    private let now = Dates.parse("2026-11-18T12:00:00+08:00")!

    private func item(_ title: String, _ dueAt: String?, _ status: AssignmentStatus = .open) -> Assignment {
        Assignment(id: 1, source: "manual", course: "数据结构", title: title, dueAt: dueAt, status: status,
                   url: nil, kind: nil, description: nil, attachments: [])
    }

    @Test func openItemsAreGroupedByHowSoonTheyAreDue() {
        let lists = Deadlines.Lists([
            item("late", "2026-11-17T23:59:00+08:00"),
            item("soon", "2026-11-20T23:59:00+08:00"),
            item("later", "2026-12-20T23:59:00+08:00"),
            item("none", nil),
            item("finished", "2026-11-19T23:59:00+08:00", .done),
            item("skipped", nil, .dismissed),
        ], now: now)
        #expect(lists.overdue.map(\.title) == ["late"])
        #expect(lists.soon.map(\.title) == ["soon"])
        #expect(lists.later.map(\.title) == ["later"])
        #expect(lists.undated.map(\.title) == ["none"])
        #expect(lists.thisWeek.map(\.title) == ["late", "soon"])
        #expect(lists.done.map(\.title) == ["finished"])
        #expect(lists.dismissed.map(\.title) == ["skipped"])
    }

    @Test func searchMatchesTitleOrCourseIgnoringCase() {
        #expect(Deadlines.matches(item("Lab 3", nil), query: "lab"))
        #expect(Deadlines.matches(item("Lab 3", nil), query: "数据"))
        #expect(!Deadlines.matches(item("Lab 3", nil), query: "物理"))
        #expect(Deadlines.matches(item("Lab 3", nil), query: "  "))
    }

    @Test func remainingTimeInWords() {
        func text(_ due: String) -> String { Deadlines.remaining(until: Dates.parse(due)!, now: now).text }
        #expect(text("2026-11-18T12:30:00+08:00") == "还剩 30 分钟")
        #expect(text("2026-11-19T12:00:00+08:00") == "还剩 24 小时")
        #expect(text("2026-11-21T12:00:00+08:00") == "还剩 3 天")
        #expect(text("2026-11-18T11:00:00+08:00") == "已截止")
        #expect(Deadlines.tone(for: Dates.parse("2026-11-19T12:00:00+08:00")!, now: now) == .danger)
        #expect(Deadlines.tone(for: Dates.parse("2026-11-24T12:00:00+08:00")!, now: now) == .warn)
        #expect(Deadlines.tone(for: Dates.parse("2026-12-24T12:00:00+08:00")!, now: now) == .neutral)
    }
}
