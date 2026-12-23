import SwiftUI

/// 进度: this week's study blocks, each course's blocks, and the assignments that are
/// overdue or due within a week. On the Mac the page ends with the token use of Claude
/// Code and Codex, which loads on its own so that the rest of the page is not held up.
struct ProgressPage: View {
    @Environment(AppModel.self) private var model
    @State private var progress = Query<Progress>()
    @State private var attempt = 0

    var body: some View {
        PageScroll {
            #if os(macOS)
            Text("学习块的完成情况、快到期的作业，以及 AI 工具用量。")
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
            #endif
            if let error = progress.error {
                InlineError(message: "无法读取数据：\(error)") { attempt += 1 }
            }
            if let data = progress.value {
                ProgressOverview(data: data)
            } else if progress.error == nil {
                LoadingView()
                    .frame(maxWidth: .infinity, minHeight: 240)
            }
            #if os(macOS)
            UsagePanel()
            #endif
        }
        .navigationTitle("进度")
        .task(id: ReloadKey(revision: model.revision, attempt: attempt)) {
            await progress.load("/api/progress", from: model.core)
        }
    }
}

/// What makes a page reload: a change anywhere in the app, or the user asking again.
struct ReloadKey: Hashable {
    let revision: Int
    let attempt: Int
}

/// The cards of the progress overview. They sit in two columns when the window is
/// wide enough for two, and in one column otherwise.
private struct ProgressOverview: View {
    let data: Progress

    private let columns = [GridItem(.adaptive(minimum: 340), spacing: 16, alignment: .top)]

    var body: some View {
        LazyVGrid(columns: columns, alignment: .leading, spacing: 16) {
            WeekRingCard(week: data.week)
            WeekTotalsCard(week: data.week, overdueCount: data.overdue.count, upcomingCount: data.upcoming.count)
            VStack(spacing: 16) {
                CourseProgressCard(courses: data.courses)
                AssignmentProgressCard(
                    title: "已逾期", emptyText: "没有逾期的作业。", items: data.overdue, isOverdue: true)
            }
            AssignmentProgressCard(
                title: "未来 7 天到期", emptyText: "未来 7 天没有到期的作业。", items: data.upcoming, isOverdue: false)
        }
    }
}
