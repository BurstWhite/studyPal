import Foundation
import StudyPalCore

/// One call into the core. The request object is retained from `SPRequest`
/// until the end event, which releases it, so the core never sees a dangling
/// context. Events arrive on background threads; the lock guards the state.
nonisolated final class CoreRequest: @unchecked Sendable {
    private enum Sink {
        case value(CheckedContinuation<Data, any Error>)
        case stream(AsyncThrowingStream<Data, any Error>.Continuation)
    }

    private let lock = NSLock()
    private let streaming: Bool
    private var sink: Sink?
    private var requestID: UInt64?
    private var cancelled = false
    private var status = 0
    private var body = Data()
    private var parser = ServerEventParser()

    private init(streaming: Bool) {
        self.streaming = streaming
    }

    /// Runs a request and returns its whole body, or throws the API's error.
    static func perform(_ method: CoreMethod, _ path: String, body: Data?) async throws -> Data {
        let request = CoreRequest(streaming: false)
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                request.start(method, path, body, sink: .value(continuation))
            }
        } onCancel: {
            request.cancel()
        }
    }

    /// Runs a POST whose response is a server-sent event stream. Each element is
    /// the data of one event. Ending the stream early cancels the request.
    static func stream(_ path: String, body: Data) -> AsyncThrowingStream<Data, any Error> {
        AsyncThrowingStream { continuation in
            let request = CoreRequest(streaming: true)
            continuation.onTermination = { [weak request] _ in request?.cancel() }
            request.start(.post, path, body, sink: .stream(continuation))
        }
    }

    private func start(_ method: CoreMethod, _ path: String, _ body: Data?, sink: Sink) {
        lock.lock()
        self.sink = sink
        lock.unlock()

        let context = Unmanaged.passRetained(self).toOpaque()
        let id: UInt64
        if let body, !body.isEmpty {
            id = body.withUnsafeBytes { raw in
                SPRequest(method.rawValue, path, raw.baseAddress?.assumingMemoryBound(to: UInt8.self),
                          Int64(raw.count), context, coreEvent)
            }
        } else {
            id = SPRequest(method.rawValue, path, nil, 0, context, coreEvent)
        }

        lock.lock()
        requestID = id
        let cancelNow = cancelled
        lock.unlock()
        if cancelNow { SPCancel(id) }
    }

    /// Asks the core to stop. The end event still follows, and then the caller gets its result.
    func cancel() {
        lock.lock()
        cancelled = true
        let id = requestID
        lock.unlock()
        if let id { SPCancel(id) }
    }

    fileprivate func receive(kind: Int32, status code: Int32, bytes: UnsafePointer<UInt8>?, length: Int64) {
        lock.lock()
        defer { lock.unlock() }
        if kind == Int32(SPEventHead) {
            status = Int(code)
        } else if kind == Int32(SPEventBody), let bytes, length > 0 {
            let chunk = Data(bytes: bytes, count: Int(length))
            if streaming, (200..<300).contains(status) {
                guard case .stream(let continuation)? = sink else { return }
                for event in parser.feed(chunk) { continuation.yield(event) }
            } else {
                body.append(chunk)
            }
        }
    }

    /// Delivers the outcome. Called once, at the end event.
    fileprivate func finish() {
        lock.lock()
        let sink = self.sink
        self.sink = nil
        let status = self.status
        let body = self.body
        let cancelled = self.cancelled
        lock.unlock()

        let succeeded = (200..<300).contains(status)
        switch sink {
        case .value(let continuation)?:
            if cancelled {
                continuation.resume(throwing: CancellationError())
            } else if succeeded {
                continuation.resume(returning: body)
            } else {
                continuation.resume(throwing: CoreError.response(status: status, body: body))
            }
        case .stream(let continuation)?:
            if succeeded {
                continuation.finish()
            } else {
                continuation.finish(throwing: CoreError.response(status: status, body: body))
            }
        case nil:
            break
        }
    }
}

/// The core's event callback. It must not capture anything, as a C function pointer.
nonisolated private let coreEvent: SPEventFunction = { context, kind, status, bytes, length in
    guard let context else { return }
    if kind == Int32(SPEventEnd) {
        Unmanaged<CoreRequest>.fromOpaque(context).takeRetainedValue().finish()
    } else {
        Unmanaged<CoreRequest>.fromOpaque(context).takeUnretainedValue()
            .receive(kind: kind, status: status, bytes: bytes, length: length)
    }
}
