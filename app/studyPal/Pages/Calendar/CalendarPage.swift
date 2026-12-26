import SwiftUI

/// 日程: the calendar of the week. The Mac shows seven day columns; the iPhone
/// shows one day or three, picked from a strip of the week. Both edit through sheets.
struct CalendarPage: View {
    @Environment(AppModel.self) private var model
    /// A day of the week on screen; on the iPhone, the selected day.
    @State private var anchor = Dates.startOfDay(Date())
    @State private var store = CalendarStore()
    @State private var editor: CalendarEditor?

    private var weekStart: Date { Dates.startOfWeek(anchor) }

    var body: some View {
        content
            .task(id: CalendarLoad(weekStart: weekStart, revision: model.revision)) {
                await store.load(weekStart: weekStart, from: model.core)
            }
            .sheet(item: $editor) { current in
                switch current {
                case .newEvent(let start):
                    EventEditor(existing: nil, draft: EventDraft(starting: start))
                case .event(let entry):
                    EventEditor(existing: entry, draft: EventDraft(editing: entry))
                case .block(let block):
                    StudyBlockEditor(block: block)
                }
            }
    }

    @ViewBuilder
    private var content: some View {
        #if os(macOS)
        CalendarWeekView(
            weekStart: weekStart,
            store: store,
            move: { weeks in anchor = Dates.addDays(anchor, 7 * weeks) },
            goToday: { anchor = Dates.startOfDay(Date()) },
            create: { start in editor = .newEvent(start: start) },
            open: open,
            sheetOpen: editor != nil)
        #else
        CalendarPhoneView(
            weekStart: weekStart,
            selected: anchor,
            store: store,
            select: { day in anchor = day },
            goToday: { anchor = Dates.startOfDay(Date()) },
            create: { start in editor = .newEvent(start: start) },
            open: open)
        #endif
    }

    private func open(_ item: CalendarItem) {
        switch item.origin {
        case .event(let entry): editor = .event(entry)
        case .block(let block): editor = .block(block)
        }
    }
}
