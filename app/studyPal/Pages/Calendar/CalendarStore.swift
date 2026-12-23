import Foundation
import Observation

/// Identifies one load of the calendar: the week, and the data revision it reflects.
struct CalendarLoad: Hashable {
    let weekStart: Date
    let revision: Int
}

/// The entries of the week on screen. Each load parses the dates once; the views
/// only compare and place the parsed items. Entries stay on screen until the
/// next week has arrived.
@MainActor
@Observable
final class CalendarStore {
    /// Events and study blocks of the loaded week; nil until the first load arrives.
    private(set) var items: [CalendarItem]?
    /// Why the last load failed, for the user; nil after a load that worked.
    private(set) var error: String?

    @ObservationIgnored private var latest = 0

    /// The days loaded from Monday: the week, and on the iPhone the two days after
    /// it, which the three-day view of a Sunday reaches into.
    private static let days = BuildFlavor.isMac ? 7 : 9

    /// Loads the week from `weekStart`, unless a later load has started since.
    func load(weekStart: Date, from core: CoreClient) async {
        latest += 1
        let ticket = latest
        let end = Dates.addDays(weekStart, Self.days)
        do {
            async let entries: [CalendarEntry] = core.get(APIPath.events(from: weekStart, to: end))
            async let blocks: [StudyBlock] = core.get(APIPath.studyBlocks(from: weekStart, to: end))
            let eventItems = try await entries.compactMap(CalendarItem.init(entry:))
            let blockItems = try await blocks.compactMap(CalendarItem.init(block:))
            guard ticket == latest else { return }
            items = eventItems + blockItems
            error = nil
        } catch is CancellationError {
            // The page moved to another week, or the data changed again.
        } catch {
            guard ticket == latest else { return }
            self.error = error.localizedDescription
        }
    }
}
