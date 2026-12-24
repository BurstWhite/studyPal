import SwiftUI

/// Today's timeline: classes, exams, own events and study blocks in order. Study
/// blocks have checkboxes; the item happening now is tagged 进行中 and a block that
/// passed without being done is tagged 没完成. Once two or more items are settled
/// they fold behind a button, so the open ones are not pushed down.
struct TodayTimelineCard: View {
    let schedule: TodaySchedule
    let savingBlocks: Set<Int>
    let onToggle: (StudyBlock, Bool) -> Void

    @State private var showsSettled = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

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
                    if schedule.foldsSettled {
                        SettledToggle(count: schedule.settled.count, isOpen: $showsSettled)
                        if showsSettled {
                            rows(schedule.settled)
                        }
                    }
                    rows(schedule.visibleItems)
                }
                .animation(reduceMotion ? nil : .easeInOut(duration: 0.2), value: showsSettled)
            }
        }
    }

    @ViewBuilder
    private func rows(_ items: [TimelineItem]) -> some View {
        ForEach(items) { item in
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

/// The button that folds the settled items away, or unfolds them.
private struct SettledToggle: View {
    let count: Int
    @Binding var isOpen: Bool

    var body: some View {
        Button {
            isOpen.toggle()
        } label: {
            HStack(spacing: 6) {
                Text("已结束 \(count) 项")
                    .font(.callout)
                Spacer(minLength: 8)
                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
                    .rotationEffect(.degrees(isOpen ? 90 : 0))
                    .accessibilityHidden(true)
            }
            .foregroundStyle(Palette.mutedText)
            .frame(maxWidth: .infinity, minHeight: minHeight, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityValue(isOpen ? "已展开" : "已收起")
    }

    /// The iPhone needs a 44 pt touch target; the Mac's pointer is precise enough for less.
    private var minHeight: CGFloat {
        #if os(macOS)
        28
        #else
        44
        #endif
    }
}

/// One row of the timeline. The row of the featured item is highlighted. A finished
/// row (an ended event, a done block) is muted; a missed block stays at full strength.
private struct TimelineRow: View {
    let item: TimelineItem
    let now: Date
    let isFeatured: Bool
    let isCurrent: Bool
    let isSaving: Bool
    let onToggle: (Bool) -> Void

    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        // Stacked at the accessibility sizes, the marker belongs to the first line.
        HStack(alignment: textSize.isAccessibilitySize ? .top : .center, spacing: 12) {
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
                        .font(.body.weight(isFinished ? .regular : .medium))
                        .foregroundStyle(isFinished ? Palette.mutedText : Palette.foreground)
                        .strikethrough(item.isDone)
                        .compactLineLimit(BuildFlavor.isMac ? 1 : 2)
                    Text(item.detail)
                        .font(.caption)
                        .foregroundStyle(Palette.mutedText)
                        .compactLineLimit(BuildFlavor.isMac ? 1 : 2)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                if isCurrent {
                    Tag("进行中", tone: .jade)
                }
                if item.isMissed(at: now) {
                    Tag("没完成", tone: .warn)
                }
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(isFeatured ? Palette.jadeSoft : Color.clear, in: RoundedRectangle(cornerRadius: 10))
    }

    private var isFinished: Bool {
        item.isFinished(at: now)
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
