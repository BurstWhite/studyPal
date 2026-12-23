import Foundation
import Observation

/// One GET whose result a page shows. Loading again keeps the last value on
/// screen until the new one arrives, and an answer that has been overtaken by a
/// later request is dropped.
@MainActor
@Observable
final class Query<Value: Decodable & Sendable> {
    private(set) var value: Value?
    /// Why the last load failed, for the user; nil after a load that worked.
    private(set) var error: String?

    @ObservationIgnored private var latest = 0

    func load(_ path: String, from core: CoreClient) async {
        latest += 1
        let ticket = latest
        do {
            let result: Value = try await core.get(path)
            guard ticket == latest else { return }
            value = result
            error = nil
        } catch is CancellationError {
            // The page went away or asked for something else.
        } catch {
            guard ticket == latest else { return }
            self.error = error.localizedDescription
        }
    }
}

/// Paths of the API's range queries.
nonisolated enum APIPath {
    static func events(from start: Date, to end: Date) -> String {
        "/api/events?from=\(Dates.isoInstant(start))&to=\(Dates.isoInstant(end))"
    }

    static func studyBlocks(from start: Date, to end: Date) -> String {
        "/api/study-blocks?from=\(Dates.isoInstant(start))&to=\(Dates.isoInstant(end))"
    }
}
