import Foundation
import Observation

/// What the 今天 page shows, loaded from the core: the day's events and study
/// blocks, the exams ahead, the assignments and the week's progress.
@MainActor
@Observable
final class TodayData {
    let events = Query<[CalendarEntry]>()
    let upcoming = Query<[CalendarEntry]>()
    let blocks = Query<[StudyBlock]>()
    let assignments = Query<[Assignment]>()
    let progress = Query<Progress>()

    /// Study blocks whose checkbox is being saved.
    private(set) var savingBlocks: Set<Int> = []
    /// Why the last change failed, for the user.
    private(set) var problem: String?

    /// The first read error of the sections the page depends on, for the user.
    var loadError: String? {
        events.error ?? upcoming.error ?? blocks.error ?? assignments.error
    }

    /// Whether the sections that make up the page have all arrived at least once.
    var isLoaded: Bool {
        events.value != nil && blocks.value != nil && assignments.value != nil
    }

    /// Loads every section for `day`. The results replace the old ones only when they arrive.
    func load(day: Date, core: CoreClient) async {
        let dayEnd = Dates.addDays(day, 1)
        let examsEnd = Dates.addDays(day, TodaySchedule.examLookaheadDays)
        async let todaysEvents: Void = events.load(APIPath.events(from: day, to: dayEnd), from: core)
        async let examsAhead: Void = upcoming.load(APIPath.events(from: day, to: examsEnd), from: core)
        async let todaysBlocks: Void = blocks.load(APIPath.studyBlocks(from: day, to: dayEnd), from: core)
        async let openWork: Void = assignments.load("/api/assignments", from: core)
        async let weekProgress: Void = progress.load("/api/progress", from: core)
        await todaysEvents
        await examsAhead
        await todaysBlocks
        await openWork
        await weekProgress
    }

    /// Ticks or unticks a study block, and tells the app the data changed once the core has saved it.
    /// The checkbox keeps its state until the reload brings the new one.
    func setDone(_ block: StudyBlock, _ done: Bool, model: AppModel) async {
        guard !savingBlocks.contains(block.id) else { return }
        savingBlocks.insert(block.id)
        problem = nil
        defer { savingBlocks.remove(block.id) }
        do {
            let _: Acknowledgement = try await model.core.patch(
                "/api/study-blocks/\(block.id)", body: StudyBlockChange(done: done))
            model.changed()
        } catch is CancellationError {
            return
        } catch {
            problem = error.localizedDescription
        }
    }
}
