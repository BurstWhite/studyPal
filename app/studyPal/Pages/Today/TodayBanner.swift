import SwiftUI

/// The featured item of the day: what is on now with how far through it we are,
/// or what comes next. Shows a line of text when nothing is left today.
struct TodayBanner: View {
    let schedule: TodaySchedule
    /// Opens the calendar. Nil where the page has no button for it.
    var onOpenCalendar: (() -> Void)?

    var body: some View {
        HStack(alignment: .center, spacing: 16) {
            if let featured = schedule.featured {
                VStack(alignment: .leading, spacing: 6) {
                    if let lead = schedule.bannerLead {
                        Text(lead)
                            .font(.callout.weight(.semibold))
                            .foregroundStyle(Palette.onJadeSoft)
                    }
                    Text(featured.title)
                        .font(.title2.weight(.semibold))
                        .foregroundStyle(Palette.foreground)
                        .lineLimit(2)
                    Text(meta(for: featured))
                        .font(.callout)
                        .foregroundStyle(Palette.mutedText)
                        .lineLimit(2)
                    if let following = schedule.bannerFollowing {
                        Text(following)
                            .font(.callout)
                            .foregroundStyle(Palette.mutedText)
                    }
                    if schedule.current != nil {
                        progressBar
                    }
                }
            } else {
                Text(schedule.idleText)
                    .font(.title3.weight(.medium))
                    .foregroundStyle(Palette.foreground)
            }
            Spacer(minLength: 8)
            #if os(macOS)
            if let onOpenCalendar {
                Button("在日程中查看", systemImage: "calendar", action: onOpenCalendar)
                    .buttonStyle(.bordered)
            }
            #endif
        }
        .padding(20)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Palette.jadeSoft, in: RoundedRectangle(cornerRadius: 14))
    }

    private func meta(for item: TimelineItem) -> String {
        [item.timeText, item.place].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }

    @ViewBuilder
    private var progressBar: some View {
        if let current = schedule.current {
            let minutes = TodaySchedule.minutes(of: current, now: schedule.now)
            Meter(done: minutes.done, total: minutes.total, label: "本时段进度")
                .padding(.top, 6)
        }
    }
}
