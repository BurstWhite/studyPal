import EventKit
import Foundation

/// The wire format of the core's `calendar` host call (`core/internal/host`).
nonisolated enum CalendarWire {
    struct Rule: Decodable {
        let freq: String
        let interval: Int
        let until: String?
        let count: Int?
    }

    /// One item to show in the system calendar.
    struct Item: Decodable {
        /// Stable identity across pushes, e.g. `event-12`.
        let key: String
        let title: String
        /// Instants, or `YYYY-MM-DD` local dates (end exclusive) when `allDay`.
        let start: String
        let end: String
        let allDay: Bool
        let location: String?
        let notes: String?
        let url: String?
        /// Reminders, as minutes before the start.
        let alarms: [Int]?
        let rule: Rule?
    }

    struct Upsert: Decodable {
        let item: Item
        /// The event this item became earlier, if any.
        let eventId: String?

        init(from decoder: any Decoder) throws {
            item = try Item(from: decoder)
            eventId = try decoder.container(keyedBy: Key.self).decodeIfPresent(String.self, forKey: .eventId)
        }

        private enum Key: String, CodingKey { case eventId }
    }

    /// One batch of changes to studyPal's calendar. Lists may arrive as null.
    struct Request: Decodable {
        let calendarId: String?
        let upserts: [Upsert]?
        let deletes: [String]?
        let verify: [String]?
        let clear: Bool?
    }

    struct Response: Encodable {
        var ok = true
        var code: String?
        var error: String?
        var calendarId: String?
        /// True when the calendar the caller knew is gone and a new one was made;
        /// identifiers from earlier runs are then void.
        var calendarRecreated = false
        var eventIds: [String: String] = [:]
        /// Of the identifiers sent in `verify`, those that no longer exist.
        var missing: [String] = []
    }
}

/// Writes studyPal's schedule into one calendar in EventKit. A port of the Mac's
/// former `studypal-eventkit` helper: the same rules for finding, creating and
/// updating events, so existing entries are updated rather than duplicated.
///
/// There is one event store, and all work runs on one serial queue, off the main thread.
nonisolated final class CalendarService: @unchecked Sendable {
    static let shared = CalendarService(title: BuildFlavor.calendarTitle)

    private struct Failure: Error {
        let code: String
        let message: String
    }

    private let title: String
    private let store = EKEventStore()
    private let queue = DispatchQueue(label: "app.studypal.calendar")

    init(title: String) {
        self.title = title
    }

    /// Applies one request. Blocks the calling thread until it is done.
    func apply(_ request: CalendarWire.Request) -> CalendarWire.Response {
        queue.sync {
            guard requestAccess() else {
                return CalendarWire.Response(ok: false, code: "denied", error: "没有日历访问权限")
            }
            // The store lives as long as the app: start from what the calendar
            // holds now, and drop what a failed request left uncommitted.
            store.reset()
            do {
                return try run(request)
            } catch {
                store.reset()
                if let failure = error as? Failure {
                    return CalendarWire.Response(ok: false, code: failure.code, error: failure.message)
                }
                return CalendarWire.Response(ok: false, code: "failed", error: error.localizedDescription)
            }
        }
    }

    private func run(_ request: CalendarWire.Request) throws -> CalendarWire.Response {
        if request.clear == true { return try clear(request) }

        var response = CalendarWire.Response()
        let (calendar, recreated) = try resolveCalendar(id: request.calendarId)
        response.calendarId = calendar.calendarIdentifier
        response.calendarRecreated = recreated
        // The caller's identifiers point into the lost calendar; it will resend.
        if recreated { return response }

        for id in request.verify ?? [] {
            if store.event(withIdentifier: id)?.calendar?.calendarIdentifier != calendar.calendarIdentifier {
                response.missing.append(id)
            }
        }

        for id in request.deletes ?? [] {
            guard let event = store.event(withIdentifier: id),
                  event.calendar?.calendarIdentifier == calendar.calendarIdentifier
            else { continue }
            try store.remove(event, span: .futureEvents, commit: false)
        }

        var written: [(key: String, event: EKEvent)] = []
        for upsert in request.upserts ?? [] {
            var event = upsert.eventId.flatMap { store.event(withIdentifier: $0) }
            // Never touch an event the user moved to another calendar.
            if event?.calendar?.calendarIdentifier != calendar.calendarIdentifier { event = nil }
            let target = event ?? EKEvent(eventStore: store)
            target.calendar = calendar
            try apply(upsert.item, to: target)
            try store.save(target, span: .futureEvents, commit: false)
            written.append((upsert.item.key, target))
        }

        try store.commit()
        for (key, event) in written {
            if let id = event.eventIdentifier { response.eventIds[key] = id }
        }
        return response
    }

    /// Deletes the calendar studyPal created. It is found by identifier only, so
    /// another calendar that happens to share the name is never touched.
    private func clear(_ request: CalendarWire.Request) throws -> CalendarWire.Response {
        if let id = request.calendarId, let calendar = store.calendar(withIdentifier: id) {
            try store.removeCalendar(calendar, commit: true)
        }
        return CalendarWire.Response()
    }

    /// Asks for calendar access, showing the system prompt the first time.
    private func requestAccess() -> Bool {
        final class Answer: @unchecked Sendable { var granted = false }
        let answer = Answer()
        let done = DispatchSemaphore(value: 0)
        store.requestFullAccessToEvents { granted, _ in
            answer.granted = granted
            done.signal()
        }
        done.wait()
        return answer.granted
    }

    /// The dedicated calendar, created on first use in the account new events
    /// normally go to (iCloud when the user has it, so alarms reach their phone).
    private func resolveCalendar(id: String?) throws -> (EKCalendar, recreated: Bool) {
        if let id, let known = store.calendar(withIdentifier: id), known.allowsContentModifications {
            return (known, false)
        }
        if id == nil,
           let sameTitle = store.calendars(for: .event).first(where: {
               $0.title == title && $0.allowsContentModifications
           }) {
            return (sameTitle, false)
        }

        let calendar = EKCalendar(for: .event, eventStore: store)
        calendar.title = title
        guard let source = store.defaultCalendarForNewEvents?.source
            ?? store.sources.first(where: { $0.sourceType == .calDAV })
            ?? store.sources.first(where: { $0.sourceType == .local })
        else {
            throw Failure(code: "failed", message: "没有可以新建日历的账户")
        }
        calendar.source = source
        #if os(iOS)
        calendar.cgColor = CGColor(red: 0x1B / 255, green: 0x6E / 255, blue: 0x5A / 255, alpha: 1)
        #endif
        try store.saveCalendar(calendar, commit: true)
        return (calendar, id != nil)
    }

    private func apply(_ item: CalendarWire.Item, to event: EKEvent) throws {
        event.title = item.title
        event.isAllDay = item.allDay
        if item.allDay {
            let start = try parseDay(item.start)
            let endExclusive = try parseDay(item.end)
            event.startDate = start
            // EventKit's all-day end is inclusive: the last covered day.
            event.endDate = max(start, endExclusive.addingTimeInterval(-1))
        } else {
            event.startDate = try parseInstant(item.start)
            event.endDate = try parseInstant(item.end)
        }
        event.location = item.location
        event.notes = item.notes
        event.url = item.url.flatMap { URL(string: $0) }
        let alarms = item.alarms ?? []
        event.alarms = alarms.isEmpty ? nil : alarms.map { EKAlarm(relativeOffset: TimeInterval(-$0 * 60)) }
        event.recurrenceRules = try item.rule.map { [try recurrence($0)] }
    }

    private func recurrence(_ rule: CalendarWire.Rule) throws -> EKRecurrenceRule {
        let frequency: EKRecurrenceFrequency
        switch rule.freq {
        case "DAILY": frequency = .daily
        case "WEEKLY": frequency = .weekly
        default: throw Failure(code: "invalid", message: "不支持的重复规则：\(rule.freq)")
        }
        var end: EKRecurrenceEnd?
        if let until = rule.until {
            end = EKRecurrenceEnd(end: try parseInstant(until))
        } else if let count = rule.count {
            end = EKRecurrenceEnd(occurrenceCount: count)
        }
        return EKRecurrenceRule(recurrenceWith: frequency, interval: max(1, rule.interval), end: end)
    }

    private func parseInstant(_ text: String) throws -> Date {
        guard let date = Dates.parse(text) else {
            throw Failure(code: "invalid", message: "无效的时间：\(text)")
        }
        return date
    }

    /// An all-day event has no zone of its own: EventKit takes the day from the
    /// device's zone, so this is not Beijing midnight.
    private func parseDay(_ text: String) throws -> Date {
        let parts = text.split(separator: "-").compactMap { Int($0) }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = .current
        guard parts.count == 3,
              let date = calendar.date(from: DateComponents(year: parts[0], month: parts[1], day: parts[2]))
        else {
            throw Failure(code: "invalid", message: "无效的日期：\(text)")
        }
        return date
    }
}
