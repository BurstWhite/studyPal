import SwiftUI

/// A short status label: how long is left, or what state something is in.
struct Tag: View {
    enum Tone {
        case neutral, jade, warn, danger
    }

    let text: String
    var tone: Tone = .neutral

    init(_ text: String, tone: Tone = .neutral) {
        self.text = text
        self.tone = tone
    }

    var body: some View {
        Text(text)
            .font(.caption.weight(.medium))
            .monospacedDigit()
            .lineLimit(1)
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .foregroundStyle(foreground)
            .background(background, in: Capsule())
            .fixedSize()
    }

    private var foreground: Color {
        switch tone {
        case .neutral: Palette.mutedText
        case .jade: Palette.onJadeSoft
        case .warn: Palette.warn
        case .danger: Palette.destructive
        }
    }

    private var background: Color {
        switch tone {
        case .neutral: Palette.muted
        case .jade: Palette.jadeSoft
        case .warn: Palette.warnSoft
        case .danger: Palette.dangerSoft
        }
    }
}

/// The dot that marks a course in lists and the calendar.
struct CourseDot: View {
    var size: CGFloat = 8

    var body: some View {
        Circle()
            .fill(Palette.course)
            .frame(width: size, height: size)
            .accessibilityHidden(true)
    }
}
