import Foundation

/// Splits a server-sent event stream into the data of each event. Comment lines
/// (the core's keep-alives) and fields other than `data` are dropped.
nonisolated struct ServerEventParser: Sendable {
    private var pending: [UInt8] = []
    private var payload: [UInt8] = []
    private var hasData = false

    /// Feeds the next bytes of the stream and returns the events they complete.
    mutating func feed(_ bytes: Data) -> [Data] {
        pending.append(contentsOf: bytes)
        var events: [Data] = []
        while let newline = pending.firstIndex(of: UInt8(ascii: "\n")) {
            var line = Array(pending[..<newline])
            pending.removeSubrange(...newline)
            if line.last == UInt8(ascii: "\r") { line.removeLast() }
            if line.isEmpty {
                if hasData { events.append(Data(payload)) }
                payload = []
                hasData = false
            } else if line.first == UInt8(ascii: ":") {
                continue
            } else if line.starts(with: Array("data:".utf8)) {
                var value = line.dropFirst(5)
                if value.first == UInt8(ascii: " ") { value = value.dropFirst() }
                if hasData { payload.append(UInt8(ascii: "\n")) }
                payload.append(contentsOf: value)
                hasData = true
            }
        }
        return events
    }
}
