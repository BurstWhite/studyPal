import Foundation
import Testing
@testable import studyPal

struct EventFormTests {
    /// Beijing time.
    private func local(_ year: Int, _ month: Int, _ day: Int, _ hour: Int = 0, _ minute: Int = 0) -> Date {
        Dates.calendar.date(from: DateComponents(year: year, month: month, day: day, hour: hour, minute: minute))!
    }

    private func draft(
        title: String = "x", allDay: Bool = false, start: Date, end: Date,
        repeat recurrence: EventRepeat = .never, lastDay: Date? = nil
    ) -> EventDraft {
        var result = EventDraft(starting: start)
        result.title = title
        result.allDay = allDay
        result.end = end
        result.recurrence = recurrence
        result.lastDay = lastDay
        return result
    }

    /// The problem a draft reports, or nil when it can be saved.
    private func problem(_ draft: EventDraft) -> CalendarProblem? {
        do {
            _ = try draft.requestBody()
            return nil
        } catch {
            return error as? CalendarProblem
        }
    }

    @Test func aRepeatingEventRoundTripsThroughItsRule() throws {
        let body = try draft(
            title: "高数习题课", start: local(2026, 11, 19, 19), end: local(2026, 11, 19, 20, 30),
            repeat: .biweekly, lastDay: local(2026, 12, 31)).requestBody()
        #expect(body.rrule == "FREQ=WEEKLY;INTERVAL=2;UNTIL=20261231T155959Z")
        let read = EventRepeat.read(body.rrule)
        #expect(read.kind == .biweekly)
        // The repetition runs through the end of the last day.
        #expect(read.until == local(2027, 1, 1).addingTimeInterval(-1))
        #expect(body.startsAt == "2026-11-19T19:00:00+08:00")
        #expect(body.endsAt == "2026-11-19T20:30:00+08:00")
    }

    @Test func allDayEventsEndTheDayAfterTheirLastDay() throws {
        let body = try draft(
            title: "运动会", allDay: true, start: local(2026, 11, 20), end: local(2026, 11, 21)).requestBody()
        #expect(body.endsAt == "2026-11-22T00:00:00+08:00")
        #expect(body.startsAt == "2026-11-20T00:00:00+08:00")
        #expect(body.rrule == nil)
        #expect(body.allDay)
    }

    @Test func problemsAreReportedInsteadOfABody() {
        #expect(problem(draft(title: " ", start: local(2026, 11, 19, 10), end: local(2026, 11, 19, 11))) == .blankTitle)
        #expect(problem(draft(start: local(2026, 11, 19, 10), end: local(2026, 11, 19, 9))) == .endBeforeStart)
        #expect(problem(draft(
            start: local(2026, 11, 19, 10), end: local(2026, 11, 19, 11),
            repeat: .daily, lastDay: local(2026, 11, 18))) == .untilBeforeStart)
    }

    @Test func theProblemsHaveTheWordingOfTheOldApps() {
        #expect(CalendarProblem.blankTitle.localizedDescription == "请填写标题")
        #expect(CalendarProblem.endBeforeStart.localizedDescription == "结束时间必须晚于开始时间")
        #expect(CalendarProblem.untilBeforeStart.localizedDescription == "重复截止日期不能早于开始时间")
    }

    @Test func rulesAreReadBackAsRepetitions() {
        #expect(EventRepeat.read(nil).kind == .never)
        #expect(EventRepeat.read("FREQ=DAILY").kind == .daily)
        #expect(EventRepeat.read("FREQ=WEEKLY").kind == .weekly)
        #expect(EventRepeat.read("FREQ=WEEKLY;INTERVAL=2").kind == .biweekly)
        #expect(EventRepeat.read("FREQ=DAILY").until == nil)
        #expect(EventRepeat.allCases.map(\.label) == ["不重复", "每天", "每周", "每两周"])
    }

    @Test func aDailyEventWithoutAnEndHasNoUntil() throws {
        let body = try draft(start: local(2026, 11, 19, 8), end: local(2026, 11, 19, 9), repeat: .daily).requestBody()
        #expect(body.rrule == "FREQ=DAILY")
    }

    @Test func movingTheStartKeepsTheDuration() {
        var result = draft(start: local(2026, 11, 19, 19), end: local(2026, 11, 19, 20, 30))
        result.setStart(local(2026, 11, 20, 8))
        #expect(result.start == local(2026, 11, 20, 8))
        #expect(result.end == local(2026, 11, 20, 9, 30))
    }

    @Test func turningAllDayOffSetsNineToTen() {
        var result = draft(allDay: true, start: local(2026, 11, 20), end: local(2026, 11, 21))
        result.setAllDay(false)
        #expect(result.start == local(2026, 11, 20, 9))
        #expect(result.end == local(2026, 11, 21, 10))
        result.setAllDay(true)
        #expect(result.start == local(2026, 11, 20))
        #expect(result.end == local(2026, 11, 21))
    }

    @Test func aRepeatingEventOpensWithItsLastDay() throws {
        let entry = CalendarEntry(
            id: 7, source: "manual", title: "运动会", location: nil, notes: nil,
            start: Dates.isoInstant(local(2026, 11, 20)), end: Dates.isoInstant(local(2026, 11, 22)), allDay: true,
            series: .init(
                startsAt: Dates.isoInstant(local(2026, 11, 20)), endsAt: Dates.isoInstant(local(2026, 11, 22)),
                rrule: "FREQ=WEEKLY;UNTIL=20261231T155959Z"))
        let opened = EventDraft(editing: entry)
        #expect(opened.end == local(2026, 11, 21))
        #expect(opened.recurrence == .weekly)
        #expect(opened.lastDay == local(2026, 12, 31))
    }

    @Test func aStudyBlockNeedsATitleAndALaterEnd() throws {
        let block = StudyBlock(id: 3, assignmentId: nil, assignmentTitle: nil, course: nil, title: "复习",
                               start: Dates.isoInstant(local(2026, 11, 19, 9)),
                               end: Dates.isoInstant(local(2026, 11, 19, 10)), minutes: 60, done: false)
        var result = StudyBlockDraft(block: block)
        let change = try result.change()
        #expect(change.startsAt == "2026-11-19T09:00:00+08:00")
        #expect(change.endsAt == "2026-11-19T10:00:00+08:00")

        result.end = result.start
        #expect(throws: CalendarProblem.endBeforeStart) { try result.change() }
        result.end = local(2026, 11, 19, 11)
        result.title = " "
        #expect(throws: CalendarProblem.blankTitle) { try result.change() }
    }
}
