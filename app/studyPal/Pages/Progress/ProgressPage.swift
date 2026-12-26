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

/// How the cards of the progress overview are arranged. Pure, so the rule is tested.
nonisolated enum ProgressLayout {
    nonisolated enum Card: Hashable, Sendable {
        case week, overdue, upcoming, courses
    }

    /// Each column is at least this wide, and columns are separated by `spacing`.
    static let minimumColumnWidth: CGFloat = 340
    static let spacing: CGFloat = 16

    static func isTwoColumns(width: CGFloat) -> Bool {
        width >= 2 * minimumColumnWidth + spacing
    }

    /// The cards of each column, top to bottom. Two columns: the week and the courses on the
    /// left, what needs action on the right. One column: what needs action comes first.
    static func columns(twoColumns: Bool, hasOverdue: Bool) -> [[Card]] {
        let overdue: [Card] = hasOverdue ? [.overdue] : []
        if twoColumns {
            return [[.week, .courses], overdue + [.upcoming]]
        }
        return [[.week] + overdue + [.upcoming, .courses]]
    }
}

/// The cards of the progress overview, in one or two stacks that start at the same top edge.
private struct ProgressOverview: View {
    let data: Progress
    /// The width the cards are laid out in. Nothing is drawn before it is known, so that the
    /// page does not open in one column and jump to two.
    @State private var width: CGFloat = 0

    var body: some View {
        let columns = ProgressLayout.columns(
            twoColumns: ProgressLayout.isTwoColumns(width: width),
            hasOverdue: !data.overdue.isEmpty)
        HStack(alignment: .top, spacing: ProgressLayout.spacing) {
            if width > 0 {
                ForEach(columns.indices, id: \.self) { index in
                    VStack(alignment: .leading, spacing: ProgressLayout.spacing) {
                        ForEach(columns[index], id: \.self) { kind in
                            card(kind)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .top)
                }
            }
        }
        .frame(maxWidth: .infinity, minHeight: 1)
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
    }

    @ViewBuilder
    private func card(_ kind: ProgressLayout.Card) -> some View {
        switch kind {
        case .week:
            WeekCard(week: data.week)
        case .overdue:
            AssignmentProgressCard(
                title: "已逾期", items: data.overdue, isOverdue: true)
        case .upcoming:
            AssignmentProgressCard(
                title: "未来 7 天到期", items: data.upcoming, isOverdue: false)
        case .courses:
            CourseProgressCard(courses: data.courses)
        }
    }
}
