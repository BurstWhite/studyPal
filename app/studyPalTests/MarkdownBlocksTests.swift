import Foundation
import Testing
@testable import studyPal

struct MarkdownBlocksTests {
    @Test func splitsATypicalReplyIntoBlocks() {
        let reply = [
            "## 本周安排",
            "",
            "我帮你排了三个学习块：",
            "- 周三 **19:00** 数据结构",
            "- 周四 20:00 线代",
            "  第二行续写",
            "",
            "1. 先做实验",
            "2. 再复习",
            "",
            "| 时间 | 内容 |",
            "|---|---|",
            "| 19:00 | 实验 |",
            "",
            "```",
            "code here",
            "```",
            "> 提示",
        ].joined(separator: "\n")
        #expect(MarkdownBlocks.parse(reply) == [
            .heading(level: 2, text: "本周安排"),
            .paragraph("我帮你排了三个学习块："),
            .list([
                MarkdownListItem(depth: 0, number: nil, text: "周三 **19:00** 数据结构"),
                MarkdownListItem(depth: 0, number: nil, text: "周四 20:00 线代 第二行续写"),
            ]),
            .list([
                MarkdownListItem(depth: 0, number: 1, text: "先做实验"),
                MarkdownListItem(depth: 0, number: 2, text: "再复习"),
            ]),
            .table([["时间", "内容"], ["19:00", "实验"]]),
            .code("code here"),
            .quote("提示"),
        ])
    }

    @Test func nestedItemsFollowTheirIndentation() {
        let blocks = MarkdownBlocks.parse("- a\n  - b\n    - c\n- d")
        #expect(blocks == [.list([
            MarkdownListItem(depth: 0, number: nil, text: "a"),
            MarkdownListItem(depth: 1, number: nil, text: "b"),
            MarkdownListItem(depth: 2, number: nil, text: "c"),
            MarkdownListItem(depth: 0, number: nil, text: "d"),
        ])])
    }

    @Test func itemsSeparatedByBlankLinesKeepTheirNumbers() {
        #expect(MarkdownBlocks.parse("1. a\n\n2. b\n3. c") == [
            .list([MarkdownListItem(depth: 0, number: 1, text: "a")]),
            .list([
                MarkdownListItem(depth: 0, number: 2, text: "b"),
                MarkdownListItem(depth: 0, number: 3, text: "c"),
            ]),
        ])
    }

    @Test func numberingRestartsInsideEachLevel() {
        let blocks = MarkdownBlocks.parse("1. x\n   - y\n2. z\n   1. p\n   2. q")
        #expect(blocks == [.list([
            MarkdownListItem(depth: 0, number: 1, text: "x"),
            MarkdownListItem(depth: 1, number: nil, text: "y"),
            MarkdownListItem(depth: 0, number: 2, text: "z"),
            MarkdownListItem(depth: 1, number: 1, text: "p"),
            MarkdownListItem(depth: 1, number: 2, text: "q"),
        ])])
    }

    @Test func headingsRulesAndParagraphsBreakEachOther() {
        #expect(MarkdownBlocks.parse("### 小标题") == [.heading(level: 3, text: "小标题")])
        #expect(MarkdownBlocks.parse("第一段\n第二行\n---\n后文") == [
            .paragraph("第一段\n第二行"),
            .rule,
            .paragraph("后文"),
        ])
        #expect(MarkdownBlocks.parse("***") == [.rule])
    }

    @Test func aCodeBlockThatIsStillStreamingKeepsWhatHasArrived() {
        #expect(MarkdownBlocks.parse("```swift\nlet a = 1\nlet b") == [.code("let a = 1\nlet b")])
        #expect(MarkdownBlocks.parse("~~~\nx\n~~~") == [.code("x")])
    }

    @Test func tablesKeepTheirCellsAndSkipTheSeparator() {
        let rows = MarkdownBlocks.parse("| a | b |\n|:---|---:|\n| 1 | 2 |")
        #expect(rows == [.table([["a", "b"], ["1", "2"]])])
    }

    @Test func windowsLineEndingsAreReadLikeOthers() {
        #expect(MarkdownBlocks.parse("一\r\n二") == MarkdownBlocks.parse("一\n二"))
    }

    @Test func aLongReplyParsesEveryItem() {
        let source = (1...5000).map { "- 第 \($0) 项" }.joined(separator: "\n")
        let blocks = MarkdownBlocks.parse(source)
        guard case .list(let items) = blocks.first else {
            Issue.record("expected one list")
            return
        }
        #expect(blocks.count == 1)
        #expect(items.count == 5000)
        #expect(items.last?.text == "第 5000 项")
    }

    @Test func onlyWebLinksStayLinks() {
        let text = MarkdownInline.attributed("[课表](https://zju.edu.cn) 和 [脚本](javascript:alert(1))")
        let links = text.runs.compactMap { $0.link }.map(\.absoluteString)
        #expect(links == ["https://zju.edu.cn"])
        #expect(String(text.characters) == "课表 和 脚本")
    }

    @Test func inlineSyntaxIsStyledAndLineBreaksKept() {
        let text = MarkdownInline.attributed("**粗体**\n第二行")
        #expect(String(text.characters) == "粗体\n第二行")
        #expect(text.runs.contains { $0.inlinePresentationIntent?.contains(.stronglyEmphasized) == true })
    }
}
