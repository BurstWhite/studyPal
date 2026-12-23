import SwiftUI

/// Today's timeline: classes, exams, own events and study blocks in order. Study
/// blocks have checkboxes; the item happening now is tagged 进行中.
struct TodayTimelineCard: View {
    let schedule: TodaySchedule
    let savingBlocks: Set<Int>
    let onToggle: (StudyBlock, Bool) -> Void

    var body: some View {
        SectionCard("今天的安排") {
            if !schedule.allDayTitles.isEmpty {
                Text("全天：\(schedule.allDayTitles.joined(separator: "、"))")
                    .font(.callout)
                    .foregroundStyle(Palette.mutedText)
            }
            if schedule.items.isEmpty {
                EmptyNote("今天没有课程、日程或学习块。")
            } else {
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(schedule.items) { item in
                        TimelineRow(
                            item: item,
                            now: schedule.now,
                            isFeatured: item == schedule.featured,
                            isCurrent: item == schedule.current,
                            isSaving: item.block.map { savingBlocks.contains($0.id) } ?? false,
                            onToggle: { done in
                                if let block = item.block { onToggle(block, done) }
                            })
                    }
                }
            }
        }
    }
}

/// One row of the timeline. The row of the featured item is highlighted; past
/// items fade unless they are current or are study blocks not yet done.
private struct TimelineRow: View {
    let item: TimelineItem
    let now: Date
    let isFeatured: Bool
    let isCurrent: Bool
    let isSaving: Bool
    let onToggle: (Bool) -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            marker
                .padding(.horizontal, markerInset)
            AdaptiveRow {
                // As wide as the bold version in every row, so that the titles line up.
                Text(item.timeText)
                    .fontWeight(.semibold)
                    .hidden()
                    .overlay(alignment: .leading) {
                        Text(item.timeText)
                            .fontWeight(isFeatured ? .semibold : .regular)
                            .foregroundStyle(isFeatured ? Palette.onJadeSoft : Palette.mutedText)
                    }
                    .font(.callout.monospacedDigit())
                    .fixedSize()
                VStack(alignment: .leading, spacing: 2) {
                    Text(item.title)
                        .font(.body.weight(.medium))
                        .foregroundStyle(item.isDone ? Palette.mutedText : Palette.foreground)
                        .strikethrough(item.isDone)
                        .compactLineLimit(1)
                    Text(item.detail)
                        .font(.caption)
                        .foregroundStyle(Palette.mutedText)
                        .compactLineLimit(1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if isCurrent {
                    Tag("进行中", tone: .jade)
                }
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(isFeatured ? Palette.jadeSoft : Color.clear, in: RoundedRectangle(cornerRadius: 10))
        .opacity(fades ? 0.55 : 1)
    }

    /// The same width as a study block's checkbox, so the times line up.
    private var markerWidth: CGFloat {
        #if os(macOS)
        20
        #else
        44
        #endif
    }

    /// The iPhone's 44 pt touch area reaches into the space around the marker.
    private var markerInset: CGFloat {
        BuildFlavor.isMac ? 0 : -10
    }

    private var fades: Bool {
        item.isPast(at: now) && !item.isDone && !isCurrent
    }

    @ViewBuilder
    private var marker: some View {
        if let block = item.block {
            CompletionCheckbox(title: block.title, isDone: block.done, busy: isSaving, onChange: onToggle)
        } else {
            Circle()
                .strokeBorder(isFeatured ? Palette.jade : Palette.mutedText, lineWidth: 2)
                .background(Circle().fill(isFeatured ? Palette.jade : Palette.card))
                .frame(width: 14, height: 14)
                .frame(width: markerWidth, height: markerWidth)
                .accessibilityHidden(true)
        }
    }
}
