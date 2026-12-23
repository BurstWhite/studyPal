import SwiftUI

/// Each course's study blocks that are planned for its assignments, and how many are done.
struct CourseProgressCard: View {
    let courses: [CourseProgress]

    private var planned: [CourseProgress] {
        courses.filter { $0.blocks > 0 }
    }

    var body: some View {
        SectionCard("各课程的学习块", systemImage: "books.vertical") {
            if planned.isEmpty {
                EmptyNote("还没有和作业关联的学习块。在「作业」页点「生成计划」，或者在「对话」里让助手帮你安排。")
            } else {
                VStack(alignment: .leading, spacing: 12) {
                    ForEach(planned) { course in
                        CourseRow(course: course)
                    }
                }
            }
        }
    }
}

private struct CourseRow: View {
    let course: CourseProgress

    var body: some View {
        HStack(spacing: 12) {
            Text(course.course)
                .lineLimit(1)
                .frame(minWidth: 72, maxWidth: 140, alignment: .leading)
            Meter(done: course.blocksDone, total: course.blocks, label: course.course)
                .frame(maxWidth: .infinity)
            Text("\(course.blocksDone) / \(course.blocks)")
                .font(.callout)
                .monospacedDigit()
                .foregroundStyle(Palette.mutedText)
        }
    }
}
