#if os(macOS)
import AppKit
import SwiftUI

/// The Mac's message field: a text view that grows with its text up to eight lines.
///
/// Return sends and Shift-Return makes a new line. Sending is decided in
/// `doCommandBy`, which AppKit calls only for keys the input method did not take:
/// while Chinese (or other) text is being composed, the Return that confirms the
/// candidate goes to the input method and never reaches this code. The
/// `hasMarkedText` check keeps that guarantee even if AppKit ever routes it here.
struct ComposerTextView: NSViewRepresentable {
    @Binding var text: String
    let onSend: () -> Void

    private static let font = NSFont.systemFont(ofSize: 14)
    private static let maxLines = 8

    func makeCoordinator() -> Coordinator {
        Coordinator(self)
    }

    func makeNSView(context: Context) -> NSScrollView {
        let textView = NSTextView()
        textView.delegate = context.coordinator
        textView.font = Self.font
        textView.textColor = .labelColor
        textView.setAccessibilityLabel("输入消息")
        textView.isRichText = false
        textView.allowsUndo = true
        textView.drawsBackground = false
        textView.textContainerInset = .zero
        textView.textContainer?.lineFragmentPadding = 0
        textView.textContainer?.widthTracksTextView = true
        textView.isVerticallyResizable = true
        textView.isHorizontallyResizable = false
        textView.autoresizingMask = [.width]
        textView.string = text

        let scroll = NSScrollView()
        scroll.documentView = textView
        scroll.drawsBackground = false
        scroll.hasVerticalScroller = true
        scroll.autohidesScrollers = true
        scroll.borderType = .noBorder
        return scroll
    }

    func updateNSView(_ scroll: NSScrollView, context: Context) {
        context.coordinator.parent = self
        guard let textView = scroll.documentView as? NSTextView, textView.string != text else { return }
        textView.string = text
    }

    func sizeThatFits(_ proposal: ProposedViewSize, nsView scroll: NSScrollView, context: Context) -> CGSize? {
        guard let textView = scroll.documentView as? NSTextView,
              let container = textView.textContainer,
              let layout = textView.layoutManager
        else { return nil }
        let width = proposal.width ?? 480
        container.containerSize = NSSize(width: width, height: .greatestFiniteMagnitude)
        layout.ensureLayout(for: container)
        let line = layout.defaultLineHeight(for: Self.font)
        let used = layout.usedRect(for: container).height
        let height = min(max(used, line), line * CGFloat(Self.maxLines))
        return CGSize(width: width, height: ceil(height))
    }

    final class Coordinator: NSObject, NSTextViewDelegate {
        var parent: ComposerTextView

        init(_ parent: ComposerTextView) {
            self.parent = parent
        }

        func textDidChange(_ notification: Notification) {
            guard let textView = notification.object as? NSTextView else { return }
            parent.text = textView.string
        }

        func textView(_ textView: NSTextView, doCommandBy selector: Selector) -> Bool {
            guard selector == #selector(NSResponder.insertNewline(_:)), !textView.hasMarkedText() else { return false }
            // Shift-Return is left to the text view, which makes a new line.
            if NSApp.currentEvent?.modifierFlags.contains(.shift) == true { return false }
            parent.onSend()
            return true
        }
    }
}
#endif
