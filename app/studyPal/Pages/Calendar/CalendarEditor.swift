import SwiftUI

/// The editor sheet the calendar has open.
enum CalendarEditor: Identifiable {
    case newEvent(start: Date)
    case event(CalendarEntry)
    case block(StudyBlock)

    var id: String {
        switch self {
        case .newEvent(let start): "new-\(start.timeIntervalSince1970)"
        case .event(let entry): "event-\(entry.occurrenceID)"
        case .block(let block): "block-\(block.id)"
        }
    }
}
