import Foundation
import Testing
@testable import studyPal

struct ModelsTests {
    private func decode<Value: Decodable>(_ type: Value.Type, _ json: String) throws -> Value {
        try JSONDecoder().decode(type, from: Data(json.utf8))
    }

    @Test func decodesAssignmentsAndKeepsUnknownStatuses() throws {
        let json = """
        {"id": 3, "source": "zju", "course": null, "title": "作业一", "dueAt": "2026-11-10T09:00:00.000Z",
         "status": "archived", "url": null, "kind": "homework", "description": null, "attachments": ["a.pdf"]}
        """
        let assignment = try decode(Assignment.self, json)
        #expect(assignment.status == .other("archived"))
        #expect(!assignment.isManual)
        #expect(assignment.attachments == ["a.pdf"])
    }

    @Test func decodesCalendarEntries() throws {
        let json = """
        {"id": 7, "source": "manual", "title": "组会", "location": null, "notes": null,
         "start": "2026-11-10T01:00:00.000Z", "end": "2026-11-10T02:00:00.000Z", "allDay": false,
         "series": {"startsAt": "2026-11-10T09:00:00+08:00", "endsAt": "2026-11-10T10:00:00+08:00", "rrule": null}}
        """
        let entry = try decode(CalendarEntry.self, json)
        #expect(entry.isManual)
        #expect(entry.occurrenceID == "7@2026-11-10T01:00:00.000Z")
    }

    @Test func decodesProgressWithEmptyLists() throws {
        let json = """
        {"week": {"start": "2026-11-08T16:00:00.000Z", "blocks": 0, "blocksDone": 0, "minutes": 0, "minutesDone": 0},
         "courses": [], "overdue": [], "upcoming": []}
        """
        let progress = try decode(Progress.self, json)
        #expect(progress.courses.isEmpty)
        #expect(progress.week.minutes == 0)
    }

    @Test func decodesChatItemsAndUnknownKinds() throws {
        let json = """
        [{"type": "user", "text": "你好"},
         {"type": "tool", "id": "c1", "name": "添加日程", "input": {"title": "复习", "n": 2},
          "result": {"ok": true, "content": "已添加"}},
         {"type": "something-new"}]
        """
        let items = try decode([ChatItem].self, json)
        #expect(items[0] == .user(text: "你好"))
        guard case .tool(let call) = items[1] else { return #expect(Bool(false), "expected a tool call") }
        #expect(call.name == "添加日程")
        #expect(call.result == ToolResult(ok: true, content: "已添加"))
        #expect(items[2] == .other)
    }

    @Test func decodesStreamEvents() throws {
        let text = try decode(ChatStreamEvent.self, #"{"type": "text", "delta": "好"}"#)
        guard case .text(let delta) = text else { return #expect(Bool(false)) }
        #expect(delta == "好")

        let approval = try decode(ChatStreamEvent.self,
            #"{"type": "tool_call", "id": "x", "name": "删除日程", "input": {}, "needsApproval": true}"#)
        guard case .toolCall(let call) = approval else { return #expect(Bool(false)) }
        #expect(call.needsApproval == true)

        let result = try decode(ChatStreamEvent.self, #"{"type": "tool_result", "id": "x", "ok": false, "declined": true}"#)
        guard case .toolResult(let id, let ok, let declined) = result else { return #expect(Bool(false)) }
        #expect(id == "x" && !ok && declined)

        let future = try decode(ChatStreamEvent.self, #"{"type": "progress-ping"}"#)
        guard case .other = future else { return #expect(Bool(false)) }
    }

    @Test func decodesProviderKindsTolerantly() throws {
        #expect(try decode(ProviderKind.self, #""opencode-go""#) == .opencodeGo)
        #expect(try decode(ProviderKind.self, #""gemini""#) == .other("gemini"))
        let encoded = try JSONEncoder().encode(ProviderKind.openAICompatible)
        #expect(String(decoding: encoded, as: UTF8.self) == #""openai-compatible""#)
    }

    @Test func decodesOptionalBodiesAndResults() throws {
        let update = try decode(UpdateInfo?.self, "null")
        #expect(update == nil)
        let test = try decode(ConnectionTest.self, #"{"ok": false, "error": "连接失败"}"#)
        #expect(test.error == "连接失败" && test.model == nil)
        let sync = try decode(SyncResult.self, """
        {"timetable": {"ok": true, "count": 4}, "exams": {"ok": false, "message": "超时"},
         "assignments": {"ok": true, "count": 0}}
        """)
        #expect(sync.exams.message == "超时")
        #expect(sync.captcha == nil)
    }

    @Test func jsonValueRoundTrips() throws {
        let value = JSONValue.object(["a": .array([.number(1), .string("x"), .null, .bool(true)])])
        let data = try JSONEncoder().encode(value)
        #expect(try JSONDecoder().decode(JSONValue.self, from: data) == value)
    }

    @Test func bodiesOmitUnsetFields() throws {
        let data = try JSONEncoder().encode(StudyBlockChange(done: true))
        #expect(String(decoding: data, as: UTF8.self) == #"{"done":true}"#)
    }
}
