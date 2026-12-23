import Foundation

/// Inline Markdown (bold, italic, code, links) as styled text.
nonisolated enum MarkdownInline {
    /// The text with its inline syntax applied. Line breaks are kept. Only web
    /// links stay links; any other address is shown as plain text.
    static func attributed(_ source: String) -> AttributedString {
        var text = (try? AttributedString(
            markdown: source,
            options: AttributedString.MarkdownParsingOptions(interpretedSyntax: .inlineOnlyPreservingWhitespace)
        )) ?? AttributedString(source)
        let foreignLinks = text.runs.compactMap { run -> Range<AttributedString.Index>? in
            guard let url = run.link else { return nil }
            let web = ["http", "https"].contains(url.scheme?.lowercased() ?? "")
            return web ? nil : run.range
        }
        for range in foreignLinks {
            text[range].link = nil
        }
        return text
    }
}
