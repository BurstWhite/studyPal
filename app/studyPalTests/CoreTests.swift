import Foundation
import Testing
@testable import studyPal

struct CoreTests {
    @Test func readsTheErrorMessageOfAFailedResponse() {
        let error = CoreError.response(status: 409, body: Data(#"{"error":"上一条消息还在处理中"}"#.utf8))
        #expect(error.localizedDescription == "上一条消息还在处理中")
        #expect(error.status == 409)
    }

    @Test func fallsBackWhenTheBodyHasNoMessage() {
        let error = CoreError.response(status: 502, body: Data("<html>".utf8))
        #expect(error.localizedDescription == "请求失败（HTTP 502）")
    }

    @Test func parsesServerEventsAcrossChunks() {
        var parser = ServerEventParser()
        var events: [String] = []
        let chunks = [": keep-alive\n\ndata: {\"type\":\"thinking\"}\n", "\ndata: {\"type\":", "\"text\"}\r\n\r\nevent: x\n\n"]
        for chunk in chunks {
            events += parser.feed(Data(chunk.utf8)).map { String(decoding: $0, as: UTF8.self) }
        }
        #expect(events == [#"{"type":"thinking"}"#, #"{"type":"text"}"#])
    }

    @Test func joinsMultilineDataFields() {
        var parser = ServerEventParser()
        let events = parser.feed(Data("data: one\ndata: two\n\n".utf8))
        #expect(events.map { String(decoding: $0, as: UTF8.self) } == ["one\ntwo"])
    }

    @Test func answersUnknownHostCallsWithAnError() throws {
        let reply = HostFunctions.answer(name: "no.such", body: Data("{}".utf8))
        let object = try JSONSerialization.jsonObject(with: Data(reply.utf8)) as? [String: String]
        #expect(object?["error"] == "未知的系统服务：no.such")
    }

    @Test func decodesCalendarRequestsWithNullLists() throws {
        let json = #"{"calendarId": null, "upserts": null, "deletes": null, "verify": null, "clear": false}"#
        let request = try JSONDecoder().decode(CalendarWire.Request.self, from: Data(json.utf8))
        #expect(request.calendarId == nil)
        #expect(request.upserts == nil)
    }

    @Test func planPromptNamesTheAssignmentAndDeadline() {
        let assignment = Assignment(id: 9, source: "zju", course: "数据结构", title: "第三章习题",
                                    dueAt: "2026-11-10T09:30:00.000Z", status: .open, url: nil,
                                    kind: "homework", description: nil, attachments: [])
        let prompt = Prompts.plan(for: assignment)
        #expect(prompt.hasPrefix("请帮我为作业「第三章习题」制定学习计划（课程：数据结构，截止："))
        #expect(prompt.contains("作业编号：9"))
    }
}
