import Foundation

/// Messages studyPal writes for the assistant on the user's behalf.
nonisolated enum Prompts {
    /// The message sent by the 今天 page's assistant card: plan tonight's free time.
    static let evening = "看看我今天剩下的时间和还没完成的作业，帮我把今晚的空档安排成学习块，避开已有的课程和日程。"

    /// The message sent for an assignment's "生成计划" button.
    static func plan(for assignment: Assignment) -> String {
        let due = assignment.dueAt.flatMap(Dates.parse).map { "截止：\(Dates.shortDueLabel($0))" } ?? "没有截止时间"
        let details = [
            assignment.course.map { "课程：\($0)" },
            due,
            "作业编号：\(assignment.id)",
        ].compactMap { $0 }
        return "请帮我为作业「\(assignment.title)」制定学习计划（\(details.joined(separator: "，"))）。"
            + "估计一下需要的总时间，把它拆成几个学习块，排进截止前的空档里。"
    }
}
