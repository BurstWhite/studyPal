import Foundation

/// An item placed in one day's time grid, in minutes from the day's midnight.
/// It takes the `column` of `columns` among the items it overlaps.
nonisolated struct PlacedItem: Identifiable, Sendable {
    let item: CalendarItem
    let startMinute: Double
    let endMinute: Double
    let column: Int
    var columns: Int

    var id: String { item.id }
}

/// The calendar's arithmetic for one day. Works on parsed items, so it can run on
/// every redraw.
nonisolated enum CalendarLayout {
    static let minutesPerDay = 24.0 * 60

    /// The timed items of `day`, clipped to the day. Items that overlap share the
    /// width: each takes the first free column, and a group of connected overlaps
    /// is as wide as its busiest moment.
    static func placeDay(_ items: [CalendarItem], on day: Date) -> [PlacedItem] {
        let dayStart = Dates.startOfDay(day)
        let dayEnd = Dates.addDays(dayStart, 1)
        let clipped = items.compactMap { item -> (item: CalendarItem, start: Double, end: Double)? in
            guard !item.allDay, item.start < dayEnd, item.end > dayStart else { return nil }
            let start = max(0, item.start.timeIntervalSince(dayStart) / 60)
            let end = min(minutesPerDay, item.end.timeIntervalSince(dayStart) / 60)
            return (item, start, end)
        }
        .sorted { ($0.start, -$0.end) < ($1.start, -$1.end) }

        var placed: [PlacedItem] = []
        var group: [Int] = []
        var groupEnd = 0.0
        var columnEnds: [Double] = []

        func closeGroup() {
            for index in group {
                placed[index].columns = columnEnds.count
            }
            group.removeAll()
            columnEnds.removeAll()
        }

        for entry in clipped {
            if !group.isEmpty && entry.start >= groupEnd { closeGroup() }
            let column = columnEnds.firstIndex(where: { $0 <= entry.start }) ?? columnEnds.count
            if column == columnEnds.count {
                columnEnds.append(entry.end)
            } else {
                columnEnds[column] = entry.end
            }
            groupEnd = max(groupEnd, entry.end)
            group.append(placed.count)
            placed.append(PlacedItem(
                item: entry.item, startMinute: entry.start, endMinute: entry.end, column: column, columns: 1))
        }
        closeGroup()
        return placed
    }

    /// The all-day items that cover `day`.
    static func allDayItems(_ items: [CalendarItem], on day: Date) -> [CalendarItem] {
        let dayStart = Dates.startOfDay(day)
        let dayEnd = Dates.addDays(dayStart, 1)
        return items.filter { $0.allDay && $0.start < dayEnd && $0.end > dayStart }
    }

    /// Minutes from the midnight of `date`'s day, in Beijing time.
    static func minuteOfDay(_ date: Date) -> Double {
        let parts = Dates.calendar.dateComponents([.hour, .minute], from: date)
        return Double((parts.hour ?? 0) * 60 + (parts.minute ?? 0))
    }

    /// Where a new event starts on `day`: the next full hour when `day` is today
    /// (capped at 23:00), otherwise nine o'clock.
    static func newEventStart(on day: Date, now: Date) -> Date {
        let midnight = Dates.startOfDay(day)
        guard Dates.isSameDay(day, now) else {
            return Dates.calendar.date(bySettingHour: 9, minute: 0, second: 0, of: midnight) ?? midnight
        }
        let hour = min(Dates.calendar.component(.hour, from: now) + 1, 23)
        return Dates.calendar.date(bySettingHour: hour, minute: 0, second: 0, of: midnight) ?? midnight
    }
}
