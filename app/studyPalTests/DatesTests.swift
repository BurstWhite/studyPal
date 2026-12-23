import Foundation
import Testing
@testable import studyPal

struct DatesTests {
    @Test func parsesInstantsWithAndWithoutMilliseconds() {
        let expected = Date(timeIntervalSince1970: 1_794_406_400)
        #expect(Dates.parse("2026-11-11T14:13:20Z") == expected)
        #expect(Dates.parse("2026-11-11T14:13:20.000Z") == expected)
        #expect(Dates.parse("2026-11-11T22:13:20+08:00") == expected)
        #expect(Dates.parse("2026-11-11T22:13:20.000+08:00") == expected)
    }

    @Test func readsSQLiteTextAsUTC() {
        #expect(Dates.parseSQLiteUTC("2026-11-11 14:13:20") == Date(timeIntervalSince1970: 1_794_406_400))
        #expect(Dates.parseSQLiteUTC("2026-11-11T14:13:20Z") == Date(timeIntervalSince1970: 1_794_406_400))
    }

    @Test func rejectsGarbage() {
        #expect(Dates.parse("明天") == nil)
        #expect(Dates.fromDateInput("2026/11/10") == nil)
    }

    @Test func writesInstantsLikeTheAPI() {
        #expect(Dates.isoInstant(Date(timeIntervalSince1970: 1_794_406_400)) == "2026-11-11T14:13:20.000Z")
    }

    @Test func writesLocalISOWithBeijingOffset() {
        let date = Dates.fromDateTimeInput("2026-11-10T09:00")!
        #expect(Dates.localISO(date) == "2026-11-10T09:00:00+08:00")
    }

    @Test func formatsInputValues() {
        let date = Dates.fromDateTimeInput("2026-03-05T07:08")!
        #expect(Dates.dateInput(date) == "2026-03-05")
        #expect(Dates.dateTimeInput(date) == "2026-03-05T07:08")
        #expect(Dates.formatTime(date) == "07:08")
        #expect(Dates.fromDateInput("2026-03-05") == Dates.startOfDay(date))
    }

    @Test func weekStartsOnMondayInBeijing() {
        // 2026-11-11 is a Wednesday.
        let wednesday = Dates.fromDateTimeInput("2026-11-11T23:30")!
        let monday = Dates.startOfWeek(wednesday)
        #expect(Dates.dateInput(monday) == "2026-11-09")
        #expect(Dates.formatTime(monday) == "00:00")
        #expect(Dates.weekdayLabel(monday) == "周一")
        #expect(Dates.weekdayLabel(Dates.addDays(monday, 6)) == "周日")
    }

    @Test func labelsTheWeekRange() {
        let monday = Dates.fromDateInput("2026-11-09")!
        #expect(Dates.formatRange(monday) == "2026 年 11 月 9 日 – 15 日")
        let crossing = Dates.fromDateInput("2026-11-30")!
        #expect(Dates.formatRange(crossing) == "2026 年 11 月 30 日 – 12 月 6 日")
    }

    @Test func formatsDueLabelsAndBuildTimes() {
        let due = Dates.fromDateTimeInput("2026-11-10T17:30")!
        #expect(Dates.shortDueLabel(due) == "11/10周二 17:30")
        #expect(Dates.formatDateTime(due) == "2026/11/10 17:30:00")
    }

    @Test func comparesDays() {
        let morning = Dates.fromDateTimeInput("2026-11-10T08:00")!
        let night = Dates.fromDateTimeInput("2026-11-10T23:00")!
        #expect(Dates.isSameDay(morning, night))
        #expect(!Dates.isSameDay(morning, Dates.addDays(morning, 1)))
    }
}
