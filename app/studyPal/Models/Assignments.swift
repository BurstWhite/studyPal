import Foundation

/// Where an assignment stands. Synced items are `open` until the user changes them.
nonisolated enum AssignmentStatus: WireEnum {
    case open, done, dismissed
    case other(String)

    init(wire: String) {
        switch wire {
        case "open": self = .open
        case "done": self = .done
        case "dismissed": self = .dismissed
        default: self = .other(wire)
        }
    }

    var wire: String {
        switch self {
        case .open: "open"
        case .done: "done"
        case .dismissed: "dismissed"
        case .other(let value): value
        }
    }
}

/// An assignment from `GET /api/assignments`.
nonisolated struct Assignment: Codable, Hashable, Sendable, Identifiable {
    let id: Int
    /// `manual` for items the user added; otherwise where the item was synced from.
    let source: String
    let course: String?
    let title: String
    /// ISO 8601 instant, or nil when there is no deadline.
    let dueAt: String?
    let status: AssignmentStatus
    /// The assignment's page on the course platform.
    let url: String?
    /// The platform's activity type, such as `homework`.
    let kind: String?
    let description: String?
    let attachments: [String]

    var isManual: Bool { source == "manual" }
}

/// Body of `POST /api/assignments`.
nonisolated struct NewAssignment: Encodable, Sendable {
    let title: String
    let course: String?
    /// ISO 8601 instant; nil for no deadline.
    let dueAt: String?
}

/// Body of `PATCH /api/assignments/:id`.
nonisolated struct AssignmentChange: Encodable, Sendable {
    let status: AssignmentStatus
}

/// Body of `POST /api/open-external`: only zju.edu.cn pages are accepted.
nonisolated struct OpenExternalRequest: Encodable, Sendable {
    let url: String
}
