import Foundation

/// One block of an assistant's reply, as `MarkdownBlocks.parse` splits it.
nonisolated enum MarkdownBlock: Equatable, Sendable {
    case heading(level: Int, text: String)
    case paragraph(String)
    case list([MarkdownListItem])
    case quote(String)
    case code(String)
    case table([[String]])
    case rule
}

/// One item of a bulleted or numbered list, possibly nested.
nonisolated struct MarkdownListItem: Equatable, Sendable {
    /// How deep the item is nested; 0 for the outermost items.
    let depth: Int
    /// The item's number among its siblings; nil for a bullet.
    let number: Int?
    let text: String
}

/// Splits Markdown into the blocks a reply is shown as. Each line is looked at a
/// fixed number of times, so a reply that is still streaming parses in linear time.
nonisolated enum MarkdownBlocks {
    static func parse(_ source: String) -> [MarkdownBlock] {
        let lines = source
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .split(separator: "\n", omittingEmptySubsequences: false)
            .map(String.init)
        var blocks: [MarkdownBlock] = []
        var index = 0
        while index < lines.count {
            let line = lines[index]
            if line.isBlank {
                index += 1
            } else if let fence = fenceMarker(line) {
                var body: [String] = []
                index += 1
                while index < lines.count, !lines[index].trimmed.hasPrefix(fence) {
                    body.append(lines[index])
                    index += 1
                }
                index += 1
                blocks.append(.code(body.joined(separator: "\n")))
            } else if let heading = heading(line) {
                blocks.append(heading)
                index += 1
            } else if isRule(line) {
                blocks.append(.rule)
                index += 1
            } else if line.trimmed.hasPrefix(">") {
                var body: [String] = []
                while index < lines.count, lines[index].trimmed.hasPrefix(">") {
                    body.append(unquote(lines[index]))
                    index += 1
                }
                blocks.append(.quote(body.joined(separator: "\n")))
            } else if bullet(line) != nil {
                let (items, next) = list(from: index, in: lines)
                blocks.append(.list(items))
                index = next
            } else if isTableRow(line) {
                var rows: [[String]] = []
                while index < lines.count, isTableRow(lines[index]) {
                    let cells = tableCells(lines[index])
                    // The |---|---| separator row is not content.
                    if !cells.allSatisfy(isSeparatorCell) { rows.append(cells) }
                    index += 1
                }
                blocks.append(.table(rows))
            } else {
                var body: [String] = []
                while index < lines.count, !lines[index].isBlank, !startsBlock(lines[index]) {
                    body.append(lines[index])
                    index += 1
                }
                blocks.append(.paragraph(body.joined(separator: "\n")))
            }
        }
        return blocks
    }

    /// The items of the list that starts at `start`, with continuation lines joined
    /// to the item above them. Nesting follows indentation.
    private static func list(from start: Int, in lines: [String]) -> ([MarkdownListItem], Int) {
        var items: [MarkdownListItem] = []
        var indents: [Int] = []
        var counters: [Int?] = []
        var index = start
        while index < lines.count, !lines[index].isBlank {
            let line = lines[index]
            if let marker = bullet(line) {
                while let top = indents.last, marker.indent < top { indents.removeLast() }
                if indents.last != marker.indent { indents.append(marker.indent) }
                let depth = indents.count - 1
                // The first number of a list counts, as items separated by blank lines are
                // lists of their own; after that the items are counted up from it.
                counters = Array(counters.prefix(depth + 1))
                while counters.count <= depth { counters.append(nil) }
                counters[depth] = marker.number.map { written in counters[depth].map { $0 + 1 } ?? written }
                items.append(MarkdownListItem(depth: depth, number: counters[depth], text: marker.text))
            } else if startsBlock(line) {
                break
            } else {
                items[items.count - 1] = items[items.count - 1].appending(line.trimmed)
            }
            index += 1
        }
        return (items, index)
    }

    /// A heading line: one to six `#`, then a space.
    private static func heading(_ line: String) -> MarkdownBlock? {
        let trimmed = line.drop { $0 == " " }
        let hashes = trimmed.prefix { $0 == "#" }.count
        guard (1...6).contains(hashes), trimmed.dropFirst(hashes).first?.isWhitespace == true else { return nil }
        return .heading(level: hashes, text: String(trimmed.dropFirst(hashes).drop { $0.isWhitespace }))
    }

    /// The opening fence of a code block (``` or ~~~), if the line is one.
    private static func fenceMarker(_ line: String) -> String? {
        let trimmed = line.trimmed
        if trimmed.hasPrefix("```") { return "```" }
        if trimmed.hasPrefix("~~~") { return "~~~" }
        return nil
    }

    /// A bullet or numbered item: its indentation, its number if it has one, and its text.
    private static func bullet(_ line: String) -> (indent: Int, number: Int?, text: String)? {
        let indent = line.prefix { $0 == " " || $0 == "\t" }.count
        let rest = line.dropFirst(indent)
        if let first = rest.first, "-*+".contains(first), rest.dropFirst().first?.isWhitespace == true {
            return (indent, nil, String(rest.dropFirst().drop { $0.isWhitespace }))
        }
        let digits = rest.prefix { $0.isASCII && $0.isNumber }
        guard let number = Int(digits), let marker = rest.dropFirst(digits.count).first, marker == "." || marker == ")",
              rest.dropFirst(digits.count + 1).first?.isWhitespace == true
        else { return nil }
        return (indent, number, String(rest.dropFirst(digits.count + 1).drop { $0.isWhitespace }))
    }

    /// A horizontal rule: three or more of the same `-`, `*` or `_`, nothing else.
    private static func isRule(_ line: String) -> Bool {
        let marks = line.filter { !$0.isWhitespace }
        guard let mark = marks.first, "-*_".contains(mark), marks.count >= 3 else { return false }
        return marks.allSatisfy { $0 == mark }
    }

    private static func isTableRow(_ line: String) -> Bool {
        let trimmed = line.trimmed
        return trimmed.count >= 2 && trimmed.hasPrefix("|") && trimmed.hasSuffix("|")
    }

    private static func tableCells(_ line: String) -> [String] {
        line.trimmed.dropFirst().dropLast().split(separator: "|", omittingEmptySubsequences: false).map { $0.trimmed }
    }

    private static func isSeparatorCell(_ cell: String) -> Bool {
        let inner = cell.trimmed.drop { $0 == ":" }.reversed().drop { $0 == ":" }
        return !inner.isEmpty && inner.allSatisfy { $0 == "-" }
    }

    /// Whether a line starts a block of its own, so a paragraph or list ends before it.
    private static func startsBlock(_ line: String) -> Bool {
        fenceMarker(line) != nil || heading(line) != nil || isRule(line)
            || line.trimmed.hasPrefix(">") || bullet(line) != nil || isTableRow(line)
    }

    private static func unquote(_ line: String) -> String {
        let rest = line.drop { $0 == " " || $0 == "\t" }.dropFirst()
        return String(rest.first == " " ? rest.dropFirst() : rest)
    }
}

nonisolated private extension MarkdownListItem {
    func appending(_ continuation: String) -> MarkdownListItem {
        MarkdownListItem(depth: depth, number: number, text: text + " " + continuation)
    }
}

nonisolated private extension String {
    var trimmed: String {
        trimmingCharacters(in: .whitespaces)
    }

    var isBlank: Bool {
        trimmed.isEmpty
    }
}

nonisolated private extension Substring {
    var trimmed: String {
        String(self).trimmed
    }
}
