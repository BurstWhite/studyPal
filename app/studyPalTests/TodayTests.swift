import Foundation
import Testing
@testable import studyPal

struct TodayTests {
    /// 2026-12-23 14:00 in Beijing: a Wednesday.
    private let now = Dates.parse("2026-12-23T14:00:00+08:00")!

    private func event(_ title: String, _ start: String, _ end: String, source: String = "zdbk",
                       allDay: Bool = false, location: String? = nil) -> CalendarEntry {
        CalendarEntry(id: 1, source: source, title: title, location: location, notes: nil,
                      start: start, end: end, allDay: allDay,
                      series: .init(startsAt: start, endsAt: end, rrule: nil))
    }

    private func block(_ id: Int, _ title: String, _ start: String, _ end: String, done: Bool = false) -> StudyBlock {
        StudyBlock(id: id, assignmentId: nil, assignmentTitle: nil, course: "数据结构", title: title,
                   start: start, end: end, minutes: 60, done: done)
    }

    private func assignment(_ id: Int, due: String?, status: AssignmentStatus = .open) -> Assignment {
        Assignment(id: id, source: "courses", course: "线性代数", title: "作业\(id)", dueAt: due, status: status,
                   url: nil, kind: nil, description: nil, attachments: [])
    }

    // MARK: Timeline

    @Test func timelineHasTimedEventsAndBlocksSoonestFirstAndNoAllDayEvents() {
        let schedule = TodaySchedule(
            events: [
                event("线代", "2026-12-23T13:25:00+08:00", "2026-12-23T15:00:00+08:00"),
                event("校运动会", "2026-12-23T00:00:00+08:00", "2026-12-25T00:00:00+08:00", allDay: true),
                event("社团例会", "2026-12-23T12:00:00+08:00", "2026-12-23T13:00:00+08:00"),
            ],
            blocks: [block(7, "写实验", "2026-12-23T09:00:00+08:00", "2026-12-23T10:00:00+08:00")],
            now: now)
        #expect(schedule.items.map(\.title) == ["写实验", "社团例会", "线代"])
        #expect(schedule.allDayTitles == ["校运动会"])
    }

    @Test func itemsStartingAtTheSameTimeKeepTheCalendarsOrder() {
        let same = "2026-12-23T10:00:00+08:00"
        let schedule = TodaySchedule(
            events: [event("课", same, "2026-12-23T11:00:00+08:00")],
            blocks: [block(1, "块", same, "2026-12-23T11:00:00+08:00")],
            now: now)
        #expect(schedule.items.map(\.title) == ["课", "块"])
    }

    @Test func itemsWithUnreadableTimesAreLeftOut() {
        let schedule = TodaySchedule(
            events: [event("坏的", "明天", "之后")],
            blocks: [block(1, "好的", "2026-12-23T10:00:00+08:00", "2026-12-23T11:00:00+08:00")],
            now: now)
        #expect(schedule.items.map(\.title) == ["好的"])
    }

    // MARK: Current, next and the banner

    @Test func currentItemIsFeaturedWithItsEndAndWhatFollows() {
        let schedule = TodaySchedule(
            events: [
                event("线代", "2026-12-23T13:25:00+08:00", "2026-12-23T15:00:00+08:00"),
                event("英语", "2026-12-23T16:00:00+08:00", "2026-12-23T17:00:00+08:00"),
            ],
            blocks: [], now: now)
        #expect(schedule.current?.title == "线代")
        #expect(schedule.next?.title == "英语")
        #expect(schedule.featured?.title == "线代")
        #expect(schedule.bannerLead == "正在进行 · 到 15:00 结束")
        #expect(schedule.bannerFollowing == "之后是 16:00 的英语")
    }

    @Test func beforeTheFirstItemTheNextOneIsFeatured() {
        let schedule = TodaySchedule(
            events: [event("英语", "2026-12-23T16:00:00+08:00", "2026-12-23T17:00:00+08:00")],
            blocks: [], now: now)
        #expect(schedule.current == nil)
        #expect(schedule.featured?.title == "英语")
        #expect(schedule.bannerLead == "接下来 · 2 小时后")
        #expect(schedule.bannerFollowing == nil)
    }

    @Test func aFinishedItemIsNotCurrentAndEndingNowIsOver() {
        let schedule = TodaySchedule(
            events: [event("早课", "2026-12-23T13:00:00+08:00", "2026-12-23T14:00:00+08:00")],
            blocks: [], now: now)
        #expect(schedule.current == nil)
        #expect(schedule.next == nil)
        #expect(schedule.featured == nil)
        #expect(schedule.idleText == "今天的安排都结束了。")
    }

    @Test func emptyDayHasItsOwnIdleText() {
        let schedule = TodaySchedule(events: [], blocks: [], now: now)
        #expect(schedule.featured == nil)
        #expect(schedule.idleText == "今天没有安排，可以自由支配。")
    }

    @Test func elapsedMinutesOfTheCurrentItem() {
        let item = TimelineItem(.block(block(1, "写", "2026-12-23T13:30:00+08:00", "2026-12-23T15:30:00+08:00")),
                                from: "2026-12-23T13:30:00+08:00", to: "2026-12-23T15:30:00+08:00")!
        let minutes = TodaySchedule.minutes(of: item, now: now)
        #expect(minutes.done == 30)
        #expect(minutes.total == 120)
        #expect(TodaySchedule.minutes(of: item, now: Dates.parse("2026-12-23T16:00:00+08:00")!).done == 120)
    }

    @Test func untilTextRoundsToTheMinute() {
        func text(minutes: Double) -> String {
            TodaySchedule.untilText(now.addingTimeInterval(minutes * 60), now: now)
        }
        #expect(text(minutes: 25) == "25 分钟后")
        #expect(text(minutes: 0) == "0 分钟后")
        #expect(text(minutes: 130) == "2 小时 10 分钟后")
        #expect(text(minutes: 120) == "2 小时后")
        #expect(text(minutes: 24.6) == "25 分钟后")
    }

    @Test func itemDetailAndSourceLabels() {
        let exam = TimelineItem(.event(event("期末", "2026-12-23T15:00:00+08:00", "2026-12-23T17:00:00+08:00",
                                              source: "exam", location: "东2-101")),
                                from: "2026-12-23T15:00:00+08:00", to: "2026-12-23T17:00:00+08:00")!
        #expect(exam.detail == "考试 · 东2-101")
        #expect(exam.timeText == "15:00–17:00")
        #expect(TimelineItem.sourceLabel("manual") == "日程")
        #expect(TimelineItem.sourceLabel("zdbk") == "课程")
    }

    @Test func dayLabelNamesTheWeekday() {
        #expect(TodaySchedule.dayLabel(now) == "12 月 23 日 周三")
    }

    // MARK: Settled and open

    @Test func settledIsPastEventsAndDoneBlocksInOrderAndTheRestIsOpen() {
        let schedule = TodaySchedule(
            events: [
                event("社团例会", "2026-12-23T12:00:00+08:00", "2026-12-23T13:00:00+08:00"),
                event("线代", "2026-12-23T13:25:00+08:00", "2026-12-23T15:00:00+08:00"),
            ],
            blocks: [
                block(1, "已做", "2026-12-23T10:00:00+08:00", "2026-12-23T11:00:00+08:00", done: true),
                block(2, "漏了", "2026-12-23T09:00:00+08:00", "2026-12-23T10:00:00+08:00"),
                block(3, "晚上", "2026-12-23T16:00:00+08:00", "2026-12-23T17:00:00+08:00", done: true),
            ],
            now: now)
        #expect(schedule.settled.map(\.title) == ["已做", "社团例会"])
        #expect(schedule.open.map(\.title) == ["漏了", "线代", "晚上"])
    }

    @Test func missedBlocksPassedUnticked() {
        let schedule = TodaySchedule(
            events: [event("早课", "2026-12-23T08:00:00+08:00", "2026-12-23T09:00:00+08:00")],
            blocks: [
                block(1, "漏了", "2026-12-23T09:00:00+08:00", "2026-12-23T10:00:00+08:00"),
                block(2, "做了", "2026-12-23T11:00:00+08:00", "2026-12-23T12:00:00+08:00", done: true),
                block(3, "未到", "2026-12-23T15:00:00+08:00", "2026-12-23T16:00:00+08:00"),
            ],
            now: now)
        let missed = schedule.items.filter { $0.isMissed(at: now) }.map(\.title)
        #expect(missed == ["漏了"])
        #expect(schedule.items.filter { $0.isFinished(at: now) }.map(\.title) == ["早课", "做了"])
    }

    @Test func tickingAMissedBlockMovesItIntoTheSettledItems() {
        let schedule = TodaySchedule(
            events: [],
            blocks: [
                block(1, "漏了", "2026-12-23T09:00:00+08:00", "2026-12-23T10:00:00+08:00", done: true),
                block(2, "未到", "2026-12-23T15:00:00+08:00", "2026-12-23T16:00:00+08:00"),
            ],
            now: now)
        #expect(schedule.settled.map(\.title) == ["漏了"])
        #expect(schedule.open.map(\.title) == ["未到"])
    }

    @Test func aDoneBlockThatHasNotStartedIsFinishedButStaysOpen() {
        let schedule = TodaySchedule(
            events: [],
            blocks: [block(1, "晚上", "2026-12-23T16:00:00+08:00", "2026-12-23T17:00:00+08:00", done: true)],
            now: now)
        #expect(schedule.items[0].isFinished(at: now))
        #expect(!schedule.items[0].isSettled(at: now))
        #expect(schedule.settled.isEmpty)
    }

    @Test func twoOrMoreSettledItemsFoldBehindTheButton() {
        let schedule = TodaySchedule(
            events: [
                event("早课", "2026-12-23T08:00:00+08:00", "2026-12-23T09:00:00+08:00"),
                event("社团", "2026-12-23T12:00:00+08:00", "2026-12-23T13:00:00+08:00"),
            ],
            blocks: [block(1, "漏了", "2026-12-23T10:00:00+08:00", "2026-12-23T11:00:00+08:00")],
            now: now)
        #expect(schedule.foldsSettled)
        #expect(schedule.visibleItems.map(\.title) == ["漏了"])
    }

    @Test func aSingleSettledItemIsShownInPlaceInTimeOrder() {
        let schedule = TodaySchedule(
            events: [event("早课", "2026-12-23T08:30:00+08:00", "2026-12-23T09:30:00+08:00")],
            blocks: [block(1, "漏了", "2026-12-23T08:00:00+08:00", "2026-12-23T09:00:00+08:00")],
            now: now)
        #expect(schedule.settled.map(\.title) == ["早课"])
        #expect(!schedule.foldsSettled)
        #expect(schedule.visibleItems.map(\.title) == ["漏了", "早课"])
    }

    @Test func noSettledItemsMeansNothingToFold() {
        let schedule = TodaySchedule(
            events: [event("英语", "2026-12-23T16:00:00+08:00", "2026-12-23T17:00:00+08:00")],
            blocks: [], now: now)
        #expect(!schedule.foldsSettled)
        #expect(schedule.visibleItems.map(\.title) == ["英语"])
    }

    // MARK: Tomorrow

    @Test func tomorrowLineNamesTheFirstTimedEntryOfTomorrowWithItsPlace() {
        let line = TodaySchedule.tomorrowLine([
            event("线性代数（甲）", "2026-12-24T10:00:00+08:00", "2026-12-24T11:40:00+08:00", location: "紫金港西2-101"),
            event("英语", "2026-12-24T14:00:00+08:00", "2026-12-24T15:00:00+08:00"),
        ], now: now)
        #expect(line == "明天第一项：10:00 线性代数（甲） · 紫金港西2-101")
    }

    @Test func tomorrowLineOmitsThePlaceWhenThereIsNone() {
        let line = TodaySchedule.tomorrowLine([
            event("英语", "2026-12-24T14:00:00+08:00", "2026-12-24T15:00:00+08:00", location: ""),
        ], now: now)
        #expect(line == "明天第一项：14:00 英语")
    }

    @Test func tomorrowLineIgnoresTheDayAfterAndAllDayEntries() {
        #expect(TodaySchedule.tomorrowLine([
            event("后天", "2026-12-25T08:00:00+08:00", "2026-12-25T09:00:00+08:00"),
            event("校运动会", "2026-12-24T00:00:00+08:00", "2026-12-25T00:00:00+08:00", allDay: true),
        ], now: now) == nil)
        #expect(TodaySchedule.tomorrowLine([
            event("校运动会", "2026-12-24T00:00:00+08:00", "2026-12-25T00:00:00+08:00", allDay: true),
            event("英语", "2026-12-24T14:00:00+08:00", "2026-12-24T15:00:00+08:00"),
        ], now: now) == "明天第一项：14:00 英语")
    }

    @Test func tomorrowLineDoesNotDependOnTheOrderOfTheEntries() {
        let late = event("英语", "2026-12-24T14:00:00+08:00", "2026-12-24T15:00:00+08:00")
        let early = event("线代", "2026-12-24T10:00:00+08:00", "2026-12-24T11:00:00+08:00")
        let same = event("甲课", "2026-12-24T10:00:00+08:00", "2026-12-24T11:00:00+08:00")
        #expect(TodaySchedule.tomorrowLine([late, early], now: now)
                == TodaySchedule.tomorrowLine([early, late], now: now))
        #expect(TodaySchedule.tomorrowLine([early, same], now: now)
                == TodaySchedule.tomorrowLine([same, early], now: now))
    }

    // MARK: Due soon

    @Test func dueSoonIsOpenItemsWithinFortyEightHoursIncludingOverdue() {
        let items = TodaySchedule.dueSoon([
            assignment(1, due: "2026-12-22T09:00:00+08:00"),
            assignment(2, due: "2026-12-25T13:59:00+08:00"),
            assignment(3, due: "2026-12-25T14:00:00+08:00"),
            assignment(4, due: "2026-12-25T14:01:00+08:00"),
            assignment(5, due: nil),
            assignment(6, due: "2026-12-24T10:00:00+08:00", status: .done),
            assignment(7, due: "2026-12-23T20:00:00+08:00", status: .dismissed),
        ], now: now)
        #expect(items.map(\.id) == [1, 2, 3])
    }

    // MARK: Exams

    @Test func examsAreExamsThatHaveNotEndedSoonestFirstWithTheirDays() {
        let exams = TodaySchedule.exams([
            event("线代期末", "2027-01-04T14:00:00+08:00", "2027-01-04T16:00:00+08:00", source: "exam", location: "西2-205"),
            event("物理期末", "2026-12-23T15:00:00+08:00", "2026-12-23T17:00:00+08:00", source: "exam"),
            event("已结束", "2026-12-23T08:00:00+08:00", "2026-12-23T10:00:00+08:00", source: "exam"),
            event("普通课", "2026-12-24T08:00:00+08:00", "2026-12-24T10:00:00+08:00", source: "zdbk"),
        ], now: now)
        #expect(exams.map(\.title) == ["物理期末", "线代期末"])
        #expect(exams.map(\.dayText) == ["今天", "12 天后"])
        #expect(exams.map(\.isUrgent) == [true, false])
        #expect(exams[1].detail == "1/4 14:00 · 西2-205")
    }

    @Test func examStartedEarlierTodayCountsAsToday() {
        let exams = TodaySchedule.exams([
            event("跨天考试", "2026-12-22T23:00:00+08:00", "2026-12-23T01:00:00+08:00", source: "exam"),
        ], now: Dates.parse("2026-12-23T00:30:00+08:00")!)
        #expect(exams.map(\.dayText) == ["今天"])
    }

    @Test func examDayTextForTomorrowAndLater() {
        let tomorrow = UpcomingExam(id: "a", title: "a", location: nil, start: now, days: 1)
        let later = UpcomingExam(id: "b", title: "b", location: nil, start: now, days: 3)
        #expect(tomorrow.dayText == "明天")
        #expect(later.dayText == "3 天后")
        #expect(later.isUrgent)
        #expect(!UpcomingExam(id: "c", title: "c", location: nil, start: now, days: 4).isUrgent)
    }
}
