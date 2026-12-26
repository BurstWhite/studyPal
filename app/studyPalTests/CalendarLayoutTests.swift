import Foundation
import Testing
@testable import studyPal

struct CalendarLayoutTests {
    /// Nov 2026 in Beijing time, day `day` at `hour`:`minute`.
    private func at(_ day: Int, _ hour: Int, _ minute: Int = 0) -> Date {
        Dates.calendar.date(from: DateComponents(year: 2026, month: 11, day: day, hour: hour, minute: minute))!
    }

    private var day: Date { at(10, 0) }

    private func entry(_ id: Int, _ start: Date, _ end: Date, allDay: Bool = false, source: String = "manual",
                       location: String? = nil) -> CalendarEntry {
        CalendarEntry(id: id, source: source, title: "e\(id)", location: location, notes: nil,
                      start: Dates.isoInstant(start), end: Dates.isoInstant(end), allDay: allDay,
                      series: .init(startsAt: Dates.isoInstant(start), endsAt: Dates.isoInstant(end), rrule: nil))
    }

    private func items(_ entries: CalendarEntry...) -> [CalendarItem] {
        entries.compactMap(CalendarItem.init(entry:))
    }

    @Test func entriesThatDoNotOverlapEachTakeTheFullWidth() {
        let placed = CalendarLayout.placeDay(
            items(entry(1, at(10, 8), at(10, 9)), entry(2, at(10, 9), at(10, 10))), on: day)
        #expect(placed.map { [$0.column, $0.columns] } == [[0, 1], [0, 1]])
        #expect(placed[0].startMinute == 480)
        #expect(placed[0].endMinute == 540)
    }

    @Test func overlappingEntriesShareTheWidthAndReuseFreedColumns() {
        let placed = CalendarLayout.placeDay(items(
            entry(1, at(10, 8), at(10, 10)),
            entry(2, at(10, 9), at(10, 11)),
            entry(3, at(10, 10), at(10, 12)),
            entry(4, at(10, 14), at(10, 15))), on: day)
        let ids = placed.map(\.item.id)
        #expect(ids == ["1@" + Dates.isoInstant(at(10, 8)), "2@" + Dates.isoInstant(at(10, 9)),
                        "3@" + Dates.isoInstant(at(10, 10)), "4@" + Dates.isoInstant(at(10, 14))])
        #expect(placed.map { [$0.column, $0.columns] } == [[0, 2], [1, 2], [0, 2], [0, 1]])
    }

    @Test func threeEntriesThatOverlapEachGetAColumnOfTheirOwn() {
        let placed = CalendarLayout.placeDay(items(
            entry(1, at(10, 9), at(10, 12)),
            entry(2, at(10, 10), at(10, 11)),
            entry(3, at(10, 10, 30), at(10, 13))), on: day)
        #expect(placed.map { [$0.column, $0.columns] } == [[0, 3], [1, 3], [2, 3]])
    }

    @Test func entriesAreClippedToTheDayAndOtherDaysAreLeftOut() {
        let placed = CalendarLayout.placeDay(items(
            entry(1, at(9, 23), at(10, 1)),
            entry(2, at(10, 23), at(11, 2)),
            entry(3, at(11, 8), at(11, 9))), on: day)
        #expect(placed.map(\.item.title) == ["e1", "e2"])
        #expect(placed.map(\.startMinute) == [0, 1380])
        #expect(placed.map(\.endMinute) == [60, 1440])
    }

    @Test func allDayEntriesAreListedSeparatelyOnEachDayTheyCover() {
        let span = items(entry(1, at(10, 0), at(12, 0), allDay: true))
        #expect(CalendarLayout.placeDay(span, on: day).isEmpty)
        #expect(CalendarLayout.allDayItems(span, on: day).count == 1)
        #expect(CalendarLayout.allDayItems(span, on: at(11, 0)).count == 1)
        #expect(CalendarLayout.allDayItems(span, on: at(12, 0)).isEmpty)
    }

    @Test func shortEntriesDropTheLocationThenTheTime() {
        let roomy = CalendarEntryDetail(width: 120, height: 60)
        #expect(roomy.showsTime && roomy.showsLocation)
        // 25 minutes at 54 pt an hour: only the title fits.
        let short = CalendarEntryDetail(width: 120, height: 20)
        #expect(!short.showsTime && !short.showsLocation)
        // Tall enough for the time, too narrow for the place.
        let narrow = CalendarEntryDetail(width: 70, height: 60)
        #expect(narrow.showsTime && !narrow.showsLocation)
        // Narrow in a three-way share: no time either.
        let sliver = CalendarEntryDetail(width: 40, height: 60)
        #expect(!sliver.showsTime && !sliver.showsLocation)
    }

    @Test func entriesAreCategorisedAndBlankLocationsAreDropped() {
        let own = CalendarItem(entry: entry(1, at(10, 9), at(10, 10), location: ""))
        #expect(own?.category == .own)
        #expect(own?.location == nil)
        let course = CalendarItem(entry: entry(2, at(10, 9), at(10, 10), source: "zju-timetable", location: "紫金港"))
        #expect(course?.category == .course)
        #expect(course?.location == "紫金港")
        #expect(CalendarItem(entry: entry(3, at(10, 9), at(10, 10), source: "exam"))?.category == .exam)
        #expect(CalendarItem(entry: entry(4, at(10, 9), at(10, 10), source: "exam"))?.allDay == false)
    }

    @Test func newEventsStartAtTheNextFullHourToday() {
        let now = at(10, 14, 20)
        #expect(CalendarLayout.newEventStart(on: now, now: now) == at(10, 15))
        let late = at(10, 23, 40)
        #expect(CalendarLayout.newEventStart(on: late, now: late) == at(10, 23))
        #expect(CalendarLayout.newEventStart(on: at(11, 0), now: now) == at(11, 9))
    }

    @Test func minutesOfTheDayCountFromMidnight() {
        #expect(CalendarLayout.minuteOfDay(at(10, 7, 45)) == 465)
    }
}
