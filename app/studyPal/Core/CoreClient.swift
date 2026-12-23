import Foundation

nonisolated enum CoreMethod: String, Sendable {
    case get = "GET", post = "POST", patch = "PATCH", put = "PUT", delete = "DELETE"
}

/// Use for a response whose body the caller does not need.
nonisolated struct Acknowledgement: Decodable, Sendable {
    init(from decoder: any Decoder) throws {}
}

/// Calls studyPal's HTTP API inside the app. Requests run on background threads,
/// so every method can be awaited from the main actor without blocking it.
/// Cancelling the calling task cancels the request in the core.
nonisolated struct CoreClient: Sendable {
    func get<Value: Decodable & Sendable>(_ path: String) async throws -> Value {
        try await send(.get, path, body: nil)
    }

    func delete<Value: Decodable & Sendable>(_ path: String) async throws -> Value {
        try await send(.delete, path, body: nil)
    }

    func post<Value: Decodable & Sendable>(_ path: String) async throws -> Value {
        try await send(.post, path, body: nil)
    }

    func post<Value: Decodable & Sendable>(_ path: String, body: some Encodable & Sendable) async throws -> Value {
        try await send(.post, path, body: try Self.encode(body))
    }

    func patch<Value: Decodable & Sendable>(_ path: String, body: some Encodable & Sendable) async throws -> Value {
        try await send(.patch, path, body: try Self.encode(body))
    }

    func put<Value: Decodable & Sendable>(_ path: String, body: some Encodable & Sendable) async throws -> Value {
        try await send(.put, path, body: try Self.encode(body))
    }

    /// POSTs a body and returns the server-sent events of the reply, each as its JSON data.
    func stream(_ path: String, body: some Encodable & Sendable) throws -> AsyncThrowingStream<Data, any Error> {
        CoreRequest.stream(path, body: try Self.encode(body))
    }

    private func send<Value: Decodable>(_ method: CoreMethod, _ path: String, body: Data?) async throws -> Value {
        let data = try await CoreRequest.perform(method, path, body: body)
        do {
            return try JSONDecoder().decode(Value.self, from: data)
        } catch {
            throw CoreError.malformed("返回的数据无法识别：\(error.localizedDescription)")
        }
    }

    private static func encode(_ value: some Encodable) throws -> Data {
        try JSONEncoder().encode(value)
    }
}
