import SwiftUI

/// 作业: the assignments synced from the course platform and the ones the user
/// added, grouped by how soon they are due. A filter and a search narrow the list.
struct DeadlinesPage: View {
    @Environment(AppModel.self) private var model
    @State private var assignments = Query<[Assignment]>()
    @State private var writes = DeadlineActions()
    @State private var filter = DeadlineFilter.open
    @State private var query = ""
    @State private var adding = false
    @State private var selected: Assignment.ID?
    @State private var deleting: Assignment?
    @State private var confirmingDelete = false

    var body: some View {
        TimelineView(.everyMinute) { context in
            let lists = Deadlines.Lists(assignments.value ?? [], now: context.date)
            listView(sections: filter.sections(lists, query: query), lists: lists, now: context.date)
        }
        .task(id: model.revision) { await assignments.load("/api/assignments", from: model.core) }
        .navigationTitle("作业")
        .searchable(text: $query, prompt: "搜索作业或课程")
        .toolbar { toolbarItems }
        .sheet(isPresented: $adding) {
            NewAssignmentForm()
        }
        .confirmation("删除这项作业？", isPresented: $confirmingDelete, message: "删除后不能恢复。", confirmTitle: "删除") {
            guard let item = deleting else { return }
            Task { await writes.perform(.delete, on: item, model: model) }
        }
        #if os(macOS)
        .pageMenu(PageMenu(newItem: "添加作业", canAddItem: !adding)) { command in
            if command == .newItem { adding = true }
        }
        #endif
        #if os(iOS)
        .navigationDestination(for: Assignment.ID.self) { id in
            DeadlineDetailScreen(id: id, items: assignments.value ?? [], writes: writes)
        }
        #endif
    }

    // MARK: Layout

    @ViewBuilder
    private func listView(sections: [DeadlineSection], lists: Deadlines.Lists, now: Date) -> some View {
        #if os(macOS)
        List(selection: $selected) {
            rows(sections, lists: lists, now: now)
        }
        .pageBackground()
        .overlay { overlay(sections) }
        .inspector(isPresented: inspecting) {
            if let item = selectedItem {
                AssignmentDetail(item: item, now: now, writes: writes, onDeleted: { selected = nil })
            }
        }
        .inspectorColumnWidth(min: 260, ideal: 300, max: 380)
        #else
        List {
            rows(sections, lists: lists, now: now)
        }
        .pageBackground()
        .overlay { overlay(sections) }
        .refreshable { await assignments.load("/api/assignments", from: model.core) }
        #endif
    }

    @ViewBuilder
    private func rows(_ sections: [DeadlineSection], lists: Deadlines.Lists, now: Date) -> some View {
        #if os(macOS)
        Section {
            Text("学在浙大的待办会自动同步。在「设置」里开启系统日历后，截止前 48 小时和 24 小时各提醒一次。")
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
        }
        #else
        Section {
            Picker("筛选作业", selection: $filter) {
                ForEach(visibleFilters(lists)) { option in
                    Text("\(option.title) \(option.count(in: lists))").tag(option)
                }
            }
            .pickerStyle(.segmented)
            .listRowInsets(EdgeInsets())
            .listRowBackground(Color.clear)
        } footer: {
            Text("学在浙大的待办会自动同步")
        }
        #endif
        if let message = writes.problem {
            Section {
                InlineError(message: message)
            }
        }
        if let error = assignments.error {
            Section {
                InlineError(message: "无法读取作业：\(error)", retry: reload)
            }
        }
        ForEach(sections) { section in
            Section {
                ForEach(section.items) { item in
                    row(item, now: now)
                }
            } header: {
                Text("\(section.title)（\(section.items.count)）")
                    .foregroundStyle(section.isOverdue ? Palette.destructive : Palette.foreground)
            }
        }
    }

    private func row(_ item: Assignment, now: Date) -> some View {
        DeadlineRow(item: item, now: now, busy: writes.isBusy(item.id), onToggleDone: { done in
            run(done ? .complete : .reopen, on: item)
        })
        #if os(macOS)
        .sidebarHover(isSelected: selected == item.id)
        .tag(item.id)
        .contextMenu {
            ForEach(DeadlineCommand.available(for: item)) { command in
                Button(command.title, systemImage: command.systemImage, role: command == .delete ? .destructive : nil) {
                    run(command, on: item)
                }
            }
        }
        #else
        .listRowBackground(Palette.card)
        .swipeActions(edge: .trailing, allowsFullSwipe: true) {
            ForEach(DeadlineCommand.available(for: item).filter { $0 != .plan && $0 != .openPlatform }) { command in
                Button(command.title, role: command == .delete ? .destructive : nil) {
                    run(command, on: item)
                }
                .tint(command == .delete ? Palette.destructive : Palette.jade)
            }
        }
        .swipeActions(edge: .leading) {
            ForEach(DeadlineCommand.available(for: item).filter { $0 == .plan }) { command in
                Button(command.title, systemImage: command.systemImage) {
                    run(command, on: item)
                }
                .tint(Palette.jade)
            }
        }
        #endif
    }

    @ViewBuilder
    private func overlay(_ sections: [DeadlineSection]) -> some View {
        if assignments.value == nil && assignments.error == nil {
            LoadingView()
        } else if assignments.value != nil && sections.isEmpty {
            let text = emptyText
            EmptyState(title: text.title, message: text.message, systemImage: "checklist")
        }
    }

    @ToolbarContentBuilder
    private var toolbarItems: some ToolbarContent {
        #if os(macOS)
        ToolbarItem(placement: .principal) {
            Picker("筛选作业", selection: $filter) {
                ForEach(visibleFilters(Deadlines.Lists(assignments.value ?? [], now: .now))) { option in
                    Text("\(option.title) \(option.count(in: Deadlines.Lists(assignments.value ?? [], now: .now)))")
                        .tag(option)
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
        }
        #endif
        ToolbarItem(placement: .primaryAction) {
            Button("添加作业", systemImage: "plus") { adding = true }
        }
    }

    // MARK: Behaviour

    /// The filters offered; the dismissed list appears only when it has something in it, or is open.
    private func visibleFilters(_ lists: Deadlines.Lists) -> [DeadlineFilter] {
        DeadlineFilter.allCases.filter { $0 != .dismissed || lists.dismissed.count > 0 || filter == .dismissed }
    }

    private var emptyText: (title: String, message: String?) {
        let search = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if !search.isEmpty {
            return ("没有和「\(search)」匹配的作业", nil)
        }
        switch filter {
        case .open:
            return ("没有待完成的作业", Self.syncHint)
        case .week:
            return ("7 天内没有到期的作业", nil)
        case .done, .dismissed:
            return ("这里还是空的", nil)
        }
    }

    private static var syncHint: String {
        #if os(macOS)
        "在「设置」里登录浙大账号后会自动同步，也可以点「添加作业」手动添加。"
        #else
        "在「我的」里登录浙大账号后会自动同步，也可以点「添加」手动添加。"
        #endif
    }

    private var selectedItem: Assignment? {
        assignments.value?.first { $0.id == selected }
    }

    /// The inspector is open while an assignment is selected.
    private var inspecting: Binding<Bool> {
        Binding(
            get: { selectedItem != nil },
            set: { if !$0 { selected = nil } })
    }

    /// Delete asks first; every other command runs at once.
    private func run(_ command: DeadlineCommand, on item: Assignment) {
        if command == .delete {
            deleting = item
            confirmingDelete = true
            return
        }
        Task { await writes.perform(command, on: item, model: model) }
    }

    private func reload() {
        Task { await assignments.load("/api/assignments", from: model.core) }
    }
}

#if os(iOS)
/// The iPhone's page for one assignment, pushed from the list. It reads the item
/// from the list, so it shows the latest state after each change.
private struct DeadlineDetailScreen: View {
    let id: Assignment.ID
    let items: [Assignment]
    let writes: DeadlineActions

    @Environment(\.dismiss) private var dismiss

    var body: some View {
        if let item = items.first(where: { $0.id == id }) {
            AssignmentDetail(item: item, now: .now, writes: writes, onDeleted: { dismiss() })
                .navigationBarTitleDisplayMode(.inline)
        } else {
            EmptyState(title: "这项作业已不存在", systemImage: "checklist")
        }
    }
}
#endif
