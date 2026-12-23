import SwiftUI
import Testing
@testable import studyPal

struct PaletteTests {
    /// SwiftUI resolves colours on its render thread too; a main-actor closure would stop the app there.
    @Test func coloursResolveOffTheMainThread() async {
        let shades = await Task.detached {
            [red(of: Palette.jade, dark: false), red(of: Palette.jade, dark: true)]
        }.value

        #expect(shades == [0x1B, 0x5C])
    }
}

/// The red part, 0 to 255, of a colour in one appearance, read on the calling thread.
nonisolated private func red(of color: Color, dark: Bool) -> Int {
    var red: CGFloat = 0
    #if os(macOS)
    NSAppearance(named: dark ? .darkAqua : .aqua)?.performAsCurrentDrawingAppearance {
        red = NSColor(color).usingColorSpace(.sRGB)?.redComponent ?? 0
    }
    #else
    UIColor(color).resolvedColor(with: UITraitCollection(userInterfaceStyle: dark ? .dark : .light))
        .getRed(&red, green: nil, blue: nil, alpha: nil)
    #endif
    return Int((red * 255).rounded())
}
