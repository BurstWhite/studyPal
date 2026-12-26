import SwiftUI

/// One day's column of the time grid, with the items placed in it.
struct GridDay: Identifiable {
    let day: Date
    let items: [PlacedItem]

    var id: Date { day }
}

/// The hour grid: a column of hour labels, then one column per day. It opens at
/// seven, or at the current hour when today is shown. A click on empty time
/// starts a new event at that hour.
struct CalendarTimeGrid: View {
    let days: [GridDay]
    let gutter: CGFloat
    let hourHeight: CGFloat
    let open: (CalendarItem) -> Void
    let create: (Date) -> Void

    private var height: CGFloat { hourHeight * 24 }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                HStack(alignment: .top, spacing: 0) {
                    hourLabels
                    ForEach(days) { day in
                        DayColumn(day: day, hourHeight: hourHeight, open: open, create: create)
                            .frame(maxWidth: .infinity)
                    }
                }
                .frame(height: height)
            }
            // Once the grid has its size; before that there is nowhere to scroll to.
            .onGeometryChange(for: Bool.self) { $0.size.height > 0 } action: { ready in
                if ready { proxy.scrollTo(openingHour, anchor: .top) }
            }
        }
    }

    /// Seven o'clock, or an hour before now when today is in view.
    private var openingHour: Int {
        guard days.contains(where: { Dates.isSameDay($0.day, Date()) }) else { return 7 }
        return max(0, Int(CalendarLayout.minuteOfDay(Date())) / 60 - 1)
    }

    private var hourLabels: some View {
        VStack(spacing: 0) {
            ForEach(0..<24, id: \.self) { hour in
                Text(hour == 0 ? "" : String(format: "%02d:00", hour))
                    .font(.system(size: 10))
                    .monospacedDigit()
                    .foregroundStyle(Palette.mutedText)
                    .offset(y: -6)
                    .frame(width: gutter - 6, height: hourHeight, alignment: .topTrailing)
                    .id(hour)
            }
        }
        .frame(width: gutter)
    }
}

/// A day's column: its hour lines, its items, and the line for the current time.
private struct DayColumn: View {
    let day: GridDay
    let hourHeight: CGFloat
    let open: (CalendarItem) -> Void
    let create: (Date) -> Void

    private var height: CGFloat { hourHeight * 24 }

    var body: some View {
        GeometryReader { geometry in
            ZStack(alignment: .topLeading) {
                Color.clear
                    .contentShape(Rectangle())
                    .gesture(SpatialTapGesture().onEnded { tap in
                        create(startTime(atY: tap.location.y))
                    })
                hourLines
                ForEach(day.items) { placed in
                    placedEntry(placed, width: geometry.size.width)
                }
                if Dates.isSameDay(day.day, Date()) {
                    nowLine
                }
            }
            .frame(width: geometry.size.width, height: height, alignment: .topLeading)
        }
        .frame(height: height)
        .overlay(alignment: .leading) {
            Rectangle().fill(Palette.border).frame(width: 1)
        }
    }

    private var hourLines: some View {
        ZStack(alignment: .topLeading) {
            ForEach(0..<24, id: \.self) { hour in
                Rectangle()
                    .fill(Palette.border)
                    .frame(height: 1)
                    .offset(y: CGFloat(hour) * hourHeight)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .allowsHitTesting(false)
    }

    private func placedEntry(_ placed: PlacedItem, width: CGFloat) -> some View {
        let slot = width / CGFloat(placed.columns)
        let boxWidth = slot - 3
        let top = CGFloat(placed.startMinute / 60) * hourHeight + 1
        let boxHeight = max(18, CGFloat((placed.endMinute - placed.startMinute) / 60) * hourHeight - 2)
        let detail = CalendarEntryDetail(width: boxWidth, height: boxHeight)
        return Button {
            open(placed.item)
        } label: {
            CalendarEntryView(item: placed.item, detail: detail)
        }
        .buttonStyle(.plain)
        .frame(width: boxWidth, height: boxHeight, alignment: .topLeading)
        .offset(x: slot * CGFloat(placed.column) + 1.5, y: top)
    }

    private var nowLine: some View {
        TimelineView(.periodic(from: .now, by: 60)) { context in
            let y = CGFloat(CalendarLayout.minuteOfDay(context.date) / 60) * hourHeight
            ZStack(alignment: .topLeading) {
                Rectangle()
                    .fill(Palette.destructive)
                    .frame(height: 2)
                Circle()
                    .fill(Palette.destructive)
                    .frame(width: 8, height: 8)
                    .offset(x: -3, y: -3)
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)
            .offset(y: y - 1)
        }
        .allowsHitTesting(false)
    }

    /// The start of the hour at the height `y` in the column.
    private func startTime(atY y: CGFloat) -> Date {
        let hour = min(max(0, (y / hourHeight).rounded(.down)), 23)
        return Dates.startOfDay(day.day).addingTimeInterval(hour * 60 * 60)
    }
}
