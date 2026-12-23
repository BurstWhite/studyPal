#if os(macOS)
import SwiftUI

/// The Mac's calendar: seven day columns with the all-day row above the hour grid,
/// the week's navigation and add in the toolbar, and clearing in a menu.
struct CalendarWeekView: View {
    @Environment(AppModel.self) private var model
    let weekStart: Date
    let store: CalendarStore
    let move: (Int) -> Void
    let goToday: () -> Void
    let create: (Date) -> Void
    let open: (CalendarItem) -> Void

    @State private var clearing = false

    private let gutter: CGFloat = 52

    private var days: [Date] {
        (0..<7).map { Dates.addDays(weekStart, $0) }
    }

    var body: some View {
        VStack(spacing: 0) {
            if let error = store.error {
                InlineError(message: "无法读取日程：\(error)", retry: { model.changed() })
                    .padding(.horizontal, 16)
                    .padding(.vertical, 8)
            }
            WeekHeader(days: days, gutter: gutter)
                .fixedSize(horizontal: false, vertical: true)
            if let items = store.items {
                if items.contains(where: \.allDay) {
                    AllDayRow(days: days, items: items, gutter: gutter, open: open)
                }
                CalendarTimeGrid(
                    days: days.map { GridDay(day: $0, items: CalendarLayout.placeDay(items, on: $0)) },
                    gutter: gutter,
                    hourHeight: 54,
                    open: open,
                    create: create)
                legend(isEmpty: items.isEmpty)
            } else if store.error == nil {
                LoadingView()
            }
        }
        .background(Palette.background)
        .navigationTitle("日程")
        .navigationSubtitle(Dates.formatRange(weekStart))
        .toolbar {
            ToolbarItem {
                ControlGroup {
                    Button { move(-1) } label: {
                        Label("上一周", systemImage: "chevron.left")
                    }
                    .keyboardShortcut(.leftArrow, modifiers: .command)
                    .help("上一周")

                    Button("今天", action: goToday)
                        .keyboardShortcut("t", modifiers: .command)

                    Button { move(1) } label: {
                        Label("下一周", systemImage: "chevron.right")
                    }
                    .keyboardShortcut(.rightArrow, modifiers: .command)
                    .help("下一周")
                }
            }
            if #available(macOS 26, *) {
                ToolbarSpacer(.fixed)
            }
            ToolbarItem {
                Button {
                    create(newEventDefault)
                } label: {
                    Label("添加日程", systemImage: "plus")
                }
                .keyboardShortcut("n", modifiers: .command)
                .help("添加日程")
            }
            ToolbarItem {
                Menu {
                    Button("清除日程…", role: .destructive) { clearing = true }
                } label: {
                    Label("更多", systemImage: "ellipsis.circle")
                }
                .help("更多")
            }
        }
        .sheet(isPresented: $clearing) {
            ClearEventsSheet()
        }
    }

    /// The start for a new event from the toolbar: this week's today, or else the Monday.
    private var newEventDefault: Date {
        let now = Date()
        let inThisWeek = Dates.startOfWeek(now) == weekStart
        return CalendarLayout.newEventStart(on: inThisWeek ? now : weekStart, now: now)
    }

    private func legend(isEmpty: Bool) -> some View {
        HStack(spacing: 16) {
            ForEach(CalendarCategory.allCases, id: \.self) { category in
                HStack(spacing: 6) {
                    RoundedRectangle(cornerRadius: 3)
                        .fill(category.soft)
                        .frame(width: 14, height: 10)
                        .overlay(alignment: .leading) {
                            category.color.frame(width: 3)
                        }
                    Text(category.label)
                }
            }
            Spacer()
            if isEmpty {
                Text("这一周没有日程。点击空白处可以添加。")
            }
        }
        .font(.caption)
        .foregroundStyle(Palette.mutedText)
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
    }
}

/// The weekday and date of each column, with today marked.
private struct WeekHeader: View {
    let days: [Date]
    let gutter: CGFloat

    var body: some View {
        HStack(spacing: 0) {
            Color.clear.frame(width: gutter)
            ForEach(days, id: \.self) { day in
                let isToday = Dates.isSameDay(day, Date())
                VStack(spacing: 4) {
                    Text(Dates.weekdayLabel(day))
                        .font(.caption)
                        .foregroundStyle(isToday ? Palette.jade : Palette.mutedText)
                    Text("\(Dates.calendar.component(.day, from: day))")
                        .font(.system(size: 15, weight: .semibold))
                        .monospacedDigit()
                        .foregroundStyle(isToday ? Palette.onJade : Palette.foreground)
                        .frame(width: 28, height: 28)
                        .background {
                            if isToday { Circle().fill(Palette.jade) }
                        }
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 8)
            }
        }
        .overlay(alignment: .bottom) {
            Divider()
        }
    }
}

/// The all-day items of each day, above the hour grid.
private struct AllDayRow: View {
    let days: [Date]
    let items: [CalendarItem]
    let gutter: CGFloat
    let open: (CalendarItem) -> Void

    var body: some View {
        HStack(alignment: .top, spacing: 0) {
            Text("全天")
                .font(.caption)
                .foregroundStyle(Palette.mutedText)
                .frame(width: gutter - 8, alignment: .trailing)
                .padding(.top, 5)
                .padding(.trailing, 8)
            ForEach(days, id: \.self) { day in
                VStack(spacing: 3) {
                    ForEach(CalendarLayout.allDayItems(items, on: day)) { item in
                        Button {
                            open(item)
                        } label: {
                            CalendarAllDayChip(item: item)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .top)
                .padding(3)
            }
        }
        .padding(.bottom, 4)
        .overlay(alignment: .bottom) {
            Divider()
        }
    }
}
#endif
