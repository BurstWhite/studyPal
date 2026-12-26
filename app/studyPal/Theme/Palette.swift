import SwiftUI
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// The colours of the desktop app (`styles/globals.css`), which the iPhone app
/// shares. Jade is the only action colour; the rest name what things are.
/// Text colours keep at least 4.5:1 on every background they are used on.
nonisolated enum Palette {
    /// The window and page background.
    static let background = Color(light: 0xF3F6F4, dark: 0x111614)
    /// White panels on the background.
    static let card = Color(light: 0xFFFFFF, dark: 0x171E1B)
    static let foreground = Color(light: 0x16211C, dark: 0xE4EBE7)
    static let mutedText = Color(light: 0x5E6B65, dark: 0x98A59F, contrast: (0x3F4A45, 0xC3CDC8))
    static let muted = Color(light: 0xEDF1EE, dark: 0x1D2521)
    static let border = Color(light: 0xDFE6E2, dark: 0x26302C, contrast: (0x7D8A84, 0x7A8781))

    /// The accent: buttons, selection and progress.
    static let jade = Color(light: 0x1B6E5A, dark: 0x5CC4A3, contrast: (0x0F4D3D, 0x8FE3C8))
    static let onJade = Color(light: 0xFFFFFF, dark: 0x0A1F18)
    static let jadeSoft = Color(light: 0xE4EFE9, dark: 0x1D3029)
    static let onJadeSoft = Color(light: 0x14513F, dark: 0x9FDCC7)

    static let destructive = Color(light: 0xB83A2B, dark: 0xEE7C6B, contrast: (0x8E2417, 0xFFA798))
    static let dangerSoft = Color(light: 0xF8E4DF, dark: 0x3B201C)
    static let warn = Color(light: 0x8F5B0E, dark: 0xE6B665, contrast: (0x6B4105, 0xF5CE8A))
    static let warnSoft = Color(light: 0xFBEFD6, dark: 0x362B16)

    // Calendar categories: courses, own events, study blocks and exams.
    static let course = Color(light: 0xD9824F, dark: 0xE89A6B)
    static let courseSoft = Color(light: 0xFCEBDF, dark: 0x382A20)
    static let activity = Color(light: 0x4E9E74, dark: 0x6CC08F)
    static let activitySoft = Color(light: 0xE0F1E6, dark: 0x1C3125)
    static let study = Color(light: 0x7E6CC8, dark: 0xA495E6)
    static let studySoft = Color(light: 0xECE8F9, dark: 0x29253E)
    static let exam = Color(light: 0xC2483A, dark: 0xE8786A)
    static let examSoft = Color(light: 0xF9E1DC, dark: 0x3D221F)
}

nonisolated extension Color {
    /// A colour that is `light` in light appearance and `dark` in dark, given as 0xRRGGBB.
    /// `contrast` replaces the two while the system's Increase Contrast setting is on.
    ///
    /// SwiftUI also resolves colours on its render thread, so the closures must not be
    /// tied to the main actor: one that is stops the app there.
    init(light: UInt32, dark: UInt32, contrast: (light: UInt32, dark: UInt32)? = nil) {
        let normal = (light: light, dark: dark)
        let strong = contrast ?? normal
        #if os(macOS)
        self.init(nsColor: NSColor(name: nil) { @Sendable appearance in
            let match = appearance.bestMatch(from: [
                .aqua, .darkAqua, .accessibilityHighContrastAqua, .accessibilityHighContrastDarkAqua,
            ])
            switch match {
            case .darkAqua: return NSColor(rgb: normal.dark)
            case .accessibilityHighContrastAqua: return NSColor(rgb: strong.light)
            case .accessibilityHighContrastDarkAqua: return NSColor(rgb: strong.dark)
            default: return NSColor(rgb: normal.light)
            }
        })
        #else
        self.init(uiColor: UIColor { @Sendable traits in
            let pair = traits.accessibilityContrast == .high ? strong : normal
            return UIColor(rgb: traits.userInterfaceStyle == .dark ? pair.dark : pair.light)
        })
        #endif
    }
}

#if os(macOS)
nonisolated private extension NSColor {
    convenience init(rgb: UInt32) {
        self.init(srgbRed: CGFloat((rgb >> 16) & 0xFF) / 255, green: CGFloat((rgb >> 8) & 0xFF) / 255,
                  blue: CGFloat(rgb & 0xFF) / 255, alpha: 1)
    }
}
#else
nonisolated private extension UIColor {
    convenience init(rgb: UInt32) {
        self.init(red: CGFloat((rgb >> 16) & 0xFF) / 255, green: CGFloat((rgb >> 8) & 0xFF) / 255,
                  blue: CGFloat(rgb & 0xFF) / 255, alpha: 1)
    }
}
#endif
