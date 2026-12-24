#if !os(macOS)
import SwiftUI

/// The iPhone's calendar: a strip of the week to pick a day, and the all-day items
/// and timeline of that day, or of three days from it. A swipe on the strip turns to
/// the next or previous week, a swipe on the timeline to the next or previous days.
struct CalendarPhoneView: View {
    @Environment(AppModel.self) private var model
    let weekStart: Date
    let selected: Date
    let store: CalendarStore
    let select: (Date) -> Void
    let goToday: () -> Void
    let create: (Date) -> Void
    let open: (CalendarItem) -> Void

    /// How many days the timeline shows: one or three.
    @State private var span = 1

    private let gutter: CGFloat = 44

    /// The days in the timeline.
    private var days: [Date] {
        (0..<span).map { Dates.addDays(selected, $0) }
    }

    var body: some View {
        VStack(spacing: 0) {
            VStack(spacing: 0) {
                header
                weekStrip
            }
            .contentShape(Rectangle())
            .simultaneousGesture(swipe(by: 7))
            if let error = store.error {
                InlineError(message: "无法读取日程：\(error)", retry: { model.changed() })
                    .padding(.horizontal, 16)
                    .padding(.vertical, 8)
            }
            if let items = store.items {
                timeline(items)
                    .simultaneousGesture(swipe(by: span))
            } else if store.error == nil {
                LoadingView()
            }
        }
        .background(Palette.background)
        .navigationTitle("日程")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarLeading) {
                Button("今天", action: goToday)
            }
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    create(CalendarLayout.newEventStart(on: selected, now: Date()))
                } label: {
                    Label("添加日程", systemImage: "plus")
                }
            }
        }
    }

    /// Moves by `count` days in the direction of a sideways swipe.
    private func swipe(by count: Int) -> some Gesture {
        DragGesture(minimumDistance: 30).onEnded { value in
            let horizontal = value.translation.width
            guard abs(horizontal) > abs(value.translation.height) * 2 else { return }
            select(Dates.addDays(selected, horizontal < 0 ? count : -count))
        }
    }

    private var header: some View {
        HStack {
            Text(Dates.formatRange(weekStart))
                .font(.subheadline)
                .foregroundStyle(Palette.mutedText)
            Spacer()
            Picker("显示几天", selection: $span) {
                Text("日").tag(1)
                Text("三日").tag(3)
            }
            .pickerStyle(.segmented)
            .fixedSize()
        }
        .padding(.horizontal, 16)
        .padding(.top, 8)
    }

    private func timeline(_ items: [CalendarItem]) -> some View {
        let allDay = items.filter { item in
            days.contains { !CalendarLayout.allDayItems([item], on: $0).isEmpty }
        }
        let columns = days.map { GridDay(day: $0, items: CalendarLayout.placeDay(items, on: $0)) }
        return VStack(spacing: 0) {
            if !allDay.isEmpty {
                VStack(spacing: 6) {
                    ForEach(allDay) { item in
                        Button {
                            open(item)
                        } label: {
                            CalendarAllDayChip(item: item)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
            }
            if span == 1 {
                if columns[0].items.isEmpty && allDay.isEmpty {
                    EmptyNote("这一天没有日程。")
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                }
            } else {
                columnTitles
            }
            CalendarTimeGrid(
                days: columns,
                gutter: gutter,
                hourHeight: 56,
                open: open,
                create: create)
                .padding(.trailing, 8)
        }
    }

    /// The weekday and date above each column, when there is more than one.
    private var columnTitles: some View {
        HStack(spacing: 0) {
            Color.clear.frame(width: gutter, height: 1)
            ForEach(days, id: \.self) { day in
                let isToday = Dates.isSameDay(day, Date())
                Text("\(Dates.weekdayLabel(day)) \(Dates.calendar.component(.day, from: day))")
                    .font(.footnote.weight(isToday ? .bold : .regular))
                    .foregroundStyle(isToday ? Palette.jade : Palette.mutedText)
                    .frame(maxWidth: .infinity)
            }
        }
        .padding(.vertical, 6)
        .overlay(alignment: .bottom) { Divider() }
    }

    private var weekStrip: some View {
        HStack(spacing: 0) {
            ForEach(0..<7, id: \.self) { offset in
                dayButton(Dates.addDays(weekStart, offset))
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
    }

    private func dayButton(_ day: Date) -> some View {
        let isSelected = Dates.isSameDay(day, selected)
        let isToday = Dates.isSameDay(day, Date())
        let dayOfMonth = Dates.calendar.component(.day, from: day)
        let month = Dates.calendar.component(.month, from: day)
        return Button {
            select(day)
        } label: {
            VStack(spacing: 4) {
                Text(Dates.weekdayLabel(day))
                    .font(.caption2)
                Text("\(dayOfMonth)")
                    .font(.body.weight(.semibold))
                    .monospacedDigit()
                    .frame(minWidth: 36, minHeight: 36)
                    .background {
                        if isSelected {
                            Circle().fill(Palette.jade)
                        } else if days.contains(where: { Dates.isSameDay($0, day) }) {
                            Circle().fill(Palette.jadeSoft)
                        } else if isToday {
                            Circle().strokeBorder(Palette.jade, lineWidth: 1.5)
                        }
                    }
                    .foregroundStyle(isSelected ? Palette.onJade : Palette.foreground)
            }
            .foregroundStyle(isSelected ? Palette.jade : Palette.mutedText)
            .frame(maxWidth: .infinity, minHeight: 56)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("\(Dates.weekdayLabel(day)) \(month)月\(dayOfMonth)日\(isToday ? "，今天" : "")")
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }
}
#endif
