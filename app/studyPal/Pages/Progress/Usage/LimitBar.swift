#if os(macOS)
import SwiftUI

/// One rate-limit window: how much of it is used, a bar that changes colour as it fills,
/// and when it resets. Says so in words when the window has no figures.
struct LimitBar: View {
    let label: String
    let window: LimitWindow?

    var body: some View {
        if let window {
            let level = LimitLevel(usedPercent: window.usedPercent)
            VStack(alignment: .leading, spacing: 6) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(label)
                    if let note = level.note {
                        Text(note)
                            .font(.caption)
                            .foregroundStyle(Palette.mutedText)
                    }
                    Spacer(minLength: 8)
                    Text("\(Int(window.usedPercent.rounded()))%")
                        .font(.body.weight(.medium))
                        .monospacedDigit()
                    if let resets = Dates.parse(window.resetsAt) {
                        Text(ProgressFormat.resetsIn(resets, now: .now))
                            .font(.caption)
                            .monospacedDigit()
                            .foregroundStyle(Palette.mutedText)
                    }
                }
                track(for: level, usedPercent: window.usedPercent)
            }
        } else {
            HStack(spacing: 8) {
                Text(label)
                Spacer(minLength: 8)
                Text("这个周期内还没有用量记录")
                    .font(.caption)
                    .foregroundStyle(Palette.mutedText)
            }
        }
    }

    private func track(for level: LimitLevel, usedPercent: Double) -> some View {
        let (fill, background) = colors(for: level)
        let share = min(1, max(0, usedPercent / 100))
        return GeometryReader { area in
            Capsule().fill(background)
            Capsule().fill(fill).frame(width: area.size.width * share)
        }
        .frame(height: 8)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(label)已用额度")
        .accessibilityValue("已用 \(Int(usedPercent.rounded()))%")
    }

    private func colors(for level: LimitLevel) -> (fill: Color, background: Color) {
        switch level {
        case .normal: (Palette.jade, Palette.muted)
        case .high: (Palette.warn, Palette.warnSoft)
        case .nearlyFull: (Palette.destructive, Palette.dangerSoft)
        }
    }
}
#endif
