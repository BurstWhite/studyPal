import SwiftUI

/// 今天: what is on now, today's timeline, the deadlines of the next two days,
/// the week's study progress, exams ahead and the assistant. The page follows the
/// clock: it re-renders every minute and loads again when the day changes.
struct TodayPage: View {
    @Environment(AppModel.self) private var model
    @State private var data = TodayData()

    var body: some View {
        TimelineView(.everyMinute) { context in
            let day = Dates.startOfDay(context.date)
            // The page measures the width it is given, which decides the columns.
            GeometryReader { proxy in
                PageScroll {
                    TodayContent(now: context.date, width: proxy.size.width, data: data)
                }
                #if os(iOS)
                .refreshable { await data.load(day: Dates.startOfDay(.now), core: model.core) }
                #endif
                .task(id: LoadKey(day: day, revision: model.revision)) {
                    await data.load(day: day, core: model.core)
                }
            }
        }
        .navigationTitle("今天")
    }
}

/// Reloads the page when the day changes or the app's data does.
private struct LoadKey: Hashable {
    let day: Date
    let revision: Int
}
