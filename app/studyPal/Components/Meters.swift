import SwiftUI

/// A circular track showing `done` out of `total`, with its caption inside.
struct Ring<Caption: View>: View {
    let done: Int
    let total: Int
    /// What the ring measures, for VoiceOver.
    let label: String
    var size: CGFloat = 148
    @ViewBuilder let caption: Caption

    private let lineWidth: CGFloat = 10

    var body: some View {
        ZStack {
            Circle().stroke(Palette.border, lineWidth: lineWidth)
            Circle()
                .trim(from: 0, to: share(done, of: total))
                .stroke(Palette.jade, style: StrokeStyle(lineWidth: lineWidth, lineCap: .round))
                .rotationEffect(.degrees(-90))
                .opacity(done == 0 ? 0 : 1)
            caption
        }
        .padding(lineWidth / 2)
        .frame(width: size, height: size)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(label)
        .accessibilityValue("\(done) / \(total)")
    }
}

/// A thin bar showing `done` out of `total`.
struct Meter: View {
    let done: Int
    let total: Int
    /// What the bar measures, for VoiceOver.
    let label: String

    var body: some View {
        GeometryReader { area in
            Capsule().fill(Palette.border)
            Capsule().fill(Palette.jade).frame(width: area.size.width * share(done, of: total))
        }
        .frame(height: 6)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(label)
        .accessibilityValue("\(done) / \(total)")
    }
}

private func share(_ done: Int, of total: Int) -> CGFloat {
    total > 0 ? min(1, CGFloat(done) / CGFloat(total)) : 0
}
