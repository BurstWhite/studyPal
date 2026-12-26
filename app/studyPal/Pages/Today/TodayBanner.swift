import SwiftUI

/// The featured item of the day: what is on now with how far through it we are,
/// or what comes next. When nothing is left today it says so, and names tomorrow's first item.
struct TodayBanner: View {
    let schedule: TodaySchedule
    /// Tomorrow's first item, from `TodaySchedule.tomorrowLine`; shown only when nothing is left today.
    let tomorrow: String?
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
                        .foregroundStyle(Palette.onJadeSoft)
                        .lineLimit(2)
                    if let following = schedule.bannerFollowing {
                        Text(following)
                            .font(.callout)
                            .foregroundStyle(Palette.onJadeSoft)
                    }
                    if schedule.current != nil {
                        progressBar
                    }
                }
            } else {
                VStack(alignment: .leading, spacing: 6) {
                    Text(schedule.idleText)
                        .font(.title3.weight(.medium))
                        .foregroundStyle(Palette.foreground)
                    if let tomorrow {
                        Text(tomorrow)
                            .font(.callout)
                            .foregroundStyle(Palette.onJadeSoft)
                    }
                }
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
