import Foundation
import Testing
@testable import studyPal

struct ToolSummaryTests {
    private func input(_ json: String) throws -> JSONValue {
        try JSONDecoder().decode(JSONValue.self, from: Data(json.utf8))
    }

    @Test func approvalCardsSpellOutTheRemindersBeingSet() throws {
        let assignment = ToolSummary(name: "set_reminders", input: try input(
            #"{"target":"assignment","id":3,"minutes_before":[1440,90]}"#))
        #expect(assignment == ToolSummary(label: "给作业设置提醒", lines: ["作业 #3", "提醒：提前 1 天、提前 1 小时 30 分钟"]))

        let cleared = ToolSummary(name: "set_reminders", input: try input(
            #"{"target":"event","id":7,"minutes_before":[]}"#))
        #expect(cleared == ToolSummary(label: "取消日程的提醒", lines: ["日程 #7"]))
    }

    @Test func newEventsAndStudyBlocksShowTheirReminders() throws {
        let event = ToolSummary(name: "create_event", input: try input("""
            {"title":"答疑","starts_at":"2026-11-12T16:00:00+08:00","ends_at":"2026-11-12T17:00:00+08:00",
             "reminders_minutes_before":[30]}
            """))
        #expect(event.label == "添加日程")
        #expect(event.lines.last == "提醒：提前 30 分钟")
        #expect(event.lines.first == "答疑 · 11/12周四 16:00–17:00")

        let blocks = ToolSummary(name: "create_study_blocks", input: try input("""
            {"blocks":[
              {"title":"写实验","starts_at":"2026-11-12T19:00:00+08:00","ends_at":"2026-11-12T20:00:00+08:00",
               "reminders_minutes_before":[0]},
              {"title":"复习","starts_at":"2026-11-13T19:00:00+08:00","ends_at":"2026-11-13T20:00:00+08:00"}]}
            """))
        #expect(blocks.label == "创建 2 个学习块")
        #expect(blocks.lines[0].hasSuffix(" · 提醒：准时"))
        #expect(!blocks.lines[1].contains("提醒"))
    }

    @Test func anEventWithoutRemindersHasNoReminderLine() throws {
        let event = ToolSummary(name: "create_event", input: try input("""
            {"title":"组会","starts_at":"2026-11-12T14:00:00+08:00","ends_at":"2026-11-12T15:00:00+08:00"}
            """))
        #expect(event.lines == ["组会 · 11/12周四 14:00–15:00"])
    }

    @Test func rangesOfDaysAndTheStudyBlockCalls() throws {
        let events = ToolSummary(name: "list_events", input: try input(
            #"{"from":"2026-11-12T00:00:00+08:00","to":"2026-11-14T00:00:00+08:00"}"#))
        #expect(events == ToolSummary(label: "查看日程", lines: ["11/12 至 11/14"]))

        let done = ToolSummary(name: "set_study_block_done", input: try input(#"{"id":4,"done":false}"#))
        #expect(done == ToolSummary(label: "把学习块标记为未完成", lines: ["学习块 #4"]))
        let missing = ToolSummary(name: "delete_study_block", input: try input("{}"))
        #expect(missing == ToolSummary(label: "删除学习块", lines: ["学习块 #?"]))
        #expect(ToolSummary(name: "unknown_tool", input: .null) == ToolSummary(label: "unknown_tool"))
    }

    @Test func leadTimesAreWrittenAsTheSettingsPageWritesThem() {
        #expect(describeLead(0) == "准时")
        #expect(describeLead(15) == "提前 15 分钟")
        #expect(describeLead(1440) == "提前 1 天")
        #expect(describeLead(1500) == "提前 1 天 1 小时")
    }
}
