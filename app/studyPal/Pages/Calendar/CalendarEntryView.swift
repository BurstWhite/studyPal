import SwiftUI

/// What fits in an entry's box. The location is dropped first when the box is
/// short or narrow, then the time. Titles are always one line, cut off with an
/// ellipsis, so nothing overlaps.
nonisolated struct CalendarEntryDetail: Equatable, Sendable {
    let showsTime: Bool
    let showsLocation: Bool

    init(width: CGFloat, height: CGFloat) {
        showsTime = height >= 32 && width >= 60
        showsLocation = showsTime && height >= 50 && width >= 96
    }
}

extension CalendarCategory {
    /// The strong colour of an entry's edge and of its legend swatch.
    @MainActor
    var color: Color {
        switch self {
        case .course: Palette.course
        case .own: Palette.activity
        case .study: Palette.study
        case .exam: Palette.exam
        }
    }

    /// The fill of an entry.
    @MainActor
    var soft: Color {
        switch self {
        case .course: Palette.courseSoft
        case .own: Palette.activitySoft
        case .study: Palette.studySoft
        case .exam: Palette.examSoft
        }
    }
}

/// An entry in the time grid: its title, and as much of its time and place as its box has room for.
struct CalendarEntryView: View {
    let item: CalendarItem
    let detail: CalendarEntryDetail

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(titleText)
                .font(.system(size: 11, weight: .semibold))
                .strikethrough(item.isDone)
                .lineLimit(1)
            if detail.showsTime {
                Text(timeText)
                    .font(.system(size: 10))
                    .monospacedDigit()
                    .lineLimit(1)
            }
            if detail.showsLocation, let location = item.location {
                Text(location)
                    .font(.system(size: 10))
                    .lineLimit(1)
            }
        }
        .foregroundStyle(Palette.foreground)
        .padding(.leading, 7)
        .padding(.trailing, 4)
        .padding(.vertical, 2)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(item.category.soft)
        .overlay(alignment: .leading) {
            item.category.color.frame(width: 3)
        }
        .clipShape(RoundedRectangle(cornerRadius: 6))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(accessibilityText)
    }

    private var titleText: String {
        (item.isDone ? "✓ " : "") + item.title
    }

    private var timeText: String {
        "\(Dates.formatTime(item.start))–\(Dates.formatTime(item.end))"
    }

    private var accessibilityText: String {
        var parts = [item.title, timeText]
        if let location = item.location { parts.append(location) }
        if item.isDone { parts.append("已完成") }
        return parts.joined(separator: "，")
    }
}

/// An all-day item: a row in the all-day area, with its title.
struct CalendarAllDayChip: View {
    let item: CalendarItem

    var body: some View {
        Text((item.isDone ? "✓ " : "") + item.title)
            .font(.caption.weight(.semibold))
            .strikethrough(item.isDone)
            .foregroundStyle(Palette.foreground)
            .lineLimit(1)
            .padding(.leading, 7)
            .padding(.trailing, 6)
            .padding(.vertical, 4)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(item.category.soft)
            .overlay(alignment: .leading) {
                item.category.color.frame(width: 3)
            }
            .clipShape(RoundedRectangle(cornerRadius: 6))
    }
}
