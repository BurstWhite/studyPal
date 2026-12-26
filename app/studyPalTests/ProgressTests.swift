import Foundation
import Testing
@testable import studyPal

struct ProgressTests {
    private let now = Dates.parse("2026-11-18T12:00:00+08:00")!

    @Test func minutesReadAsHoursAndMinutes() {
        #expect(ProgressFormat.minutes(0) == "0 分")
        #expect(ProgressFormat.minutes(45) == "45 分")
        #expect(ProgressFormat.minutes(60) == "1 小时")
        #expect(ProgressFormat.minutes(210) == "3 小时 30 分")
    }

    @Test func tokenCountsAreCompact() {
        #expect(ProgressFormat.tokens(950) == "950")
        #expect(ProgressFormat.tokens(999) == "999")
        #expect(ProgressFormat.tokens(1000) == "1.0K")
        #expect(ProgressFormat.tokens(9_120) == "9.1K")
        #expect(ProgressFormat.tokens(12_900) == "13K")
        #expect(ProgressFormat.tokens(123_456) == "123K")
        #expect(ProgressFormat.tokens(4_200_000) == "4.2M")
        #expect(ProgressFormat.tokens(12_345_678) == "12M")
    }

    @Test func percentOfBlocksDone() {
        #expect(ProgressFormat.percent(done: 1, total: 3) == "33%")
        #expect(ProgressFormat.percent(done: 2, total: 3) == "67%")
        #expect(ProgressFormat.percent(done: 0, total: 0) == nil)
    }

    @Test func resetTimeInMinutesHoursOrDays() {
        func text(_ minutes: Double) -> String {
            ProgressFormat.resetsIn(now.addingTimeInterval(minutes * 60), now: now)
        }
        #expect(text(0) == "0 分钟后重置")
        #expect(text(-5) == "0 分钟后重置")
        #expect(text(42) == "42 分钟后重置")
        #expect(text(125) == "2 小时 5 分后重置")
        #expect(text(47 * 60) == "47 小时 0 分后重置")
        #expect(text(50 * 60) == "2 天后重置")
    }

    @Test func recordedTimeIsBeijingClock() {
        let recorded = Dates.parse("2026-11-10T01:30:00Z")!
        #expect(ProgressFormat.recordedAt(recorded) == "11/10 09:30")
    }

    @Test func limitLevelsWarnAsWindowsFill() {
        #expect(LimitLevel(usedPercent: 74.9) == .normal)
        #expect(LimitLevel(usedPercent: 75) == .high)
        #expect(LimitLevel(usedPercent: 89.9) == .high)
        #expect(LimitLevel(usedPercent: 90) == .nearlyFull)
        #expect(LimitLevel(usedPercent: 120) == .nearlyFull)
        #expect(LimitLevel.normal.note == nil)
        #expect(LimitLevel.high.note == "用量较高")
        #expect(LimitLevel.nearlyFull.note == "即将用完")
    }

    @Test func twoColumnsNeedTwoCardsOf340Points() {
        #expect(!ProgressLayout.isTwoColumns(width: 695))
        #expect(ProgressLayout.isTwoColumns(width: 696))
    }

    @Test func twoColumnsKeepTheWeekAndTheCoursesApartFromWhatNeedsAction() {
        #expect(ProgressLayout.columns(twoColumns: true, hasOverdue: true)
            == [[.week, .courses], [.overdue, .upcoming]])
        #expect(ProgressLayout.columns(twoColumns: true, hasOverdue: false)
            == [[.week, .courses], [.upcoming]])
    }

    @Test func oneColumnPutsWhatNeedsActionFirst() {
        #expect(ProgressLayout.columns(twoColumns: false, hasOverdue: true)
            == [[.week, .overdue, .upcoming, .courses]])
        #expect(ProgressLayout.columns(twoColumns: false, hasOverdue: false)
            == [[.week, .upcoming, .courses]])
    }

    @Test func decodesUsageReportFromTheCore() throws {
        let json = """
        {"claude": {"found": true,
                    "tokens": {"last5h": {"requests": 2, "input": 10, "cacheWrite": 5, "cacheRead": 100, "output": 7, "total": 122},
                               "today": {"requests": 2, "input": 10, "cacheWrite": 5, "cacheRead": 100, "output": 7, "total": 122},
                               "last7d": {"requests": 9, "input": 40, "cacheWrite": 5, "cacheRead": 800, "output": 70, "total": 915}},
                    "limits": {"fiveHour": {"usedPercent": 42.5, "resetsAt": "2026-11-18T06:00:00.000Z"},
                               "sevenDay": null, "capturedAt": "2026-11-18T03:00:00.000Z"},
                    "bridge": {"installed": true, "settingsPath": "/x/settings.json", "currentCommand": null}},
         "codex": {"found": false,
                   "tokens": {"last5h": {"requests": 0, "input": 0, "cacheWrite": 0, "cacheRead": 0, "output": 0, "total": 0},
                              "today": {"requests": 0, "input": 0, "cacheWrite": 0, "cacheRead": 0, "output": 0, "total": 0},
                              "last7d": {"requests": 0, "input": 0, "cacheWrite": 0, "cacheRead": 0, "output": 0, "total": 0}},
                   "limits": null}}
        """
        let report = try JSONDecoder().decode(UsageReport.self, from: Data(json.utf8))
        #expect(report.claude.found)
        #expect(report.claude.tokens.last7d.total == 915)
        #expect(report.claude.limits?.fiveHour?.usedPercent == 42.5)
        #expect(report.claude.limits?.sevenDay == nil)
        #expect(report.claude.bridge.installed)
        #expect(!report.codex.found)
        #expect(report.codex.limits == nil)
    }
}
