import Foundation

/// A string-valued enum on the wire. Values this build does not know decode to
/// `.other`, so an older app keeps working when the core adds a new one.
nonisolated protocol WireEnum: Codable, Hashable, Sendable {
    init(wire: String)
    var wire: String { get }
}

nonisolated extension WireEnum {
    init(from decoder: any Decoder) throws {
        self.init(wire: try decoder.singleValueContainer().decode(String.self))
    }

    func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(wire)
    }
}
