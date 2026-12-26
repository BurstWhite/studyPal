// Command bridge is studyPal's core as a C static library, linked into the
// SwiftUI app. app/CoreBridge/StudyPalCore.h describes the interface.
package main

/*
#cgo CFLAGS: -I${SRCDIR}/../../app/CoreBridge -DSP_TYPES_ONLY
#include <stdlib.h>
#include "StudyPalCore.h"

static inline void sp_send_event(SPEventFunction on_event, void *context, int32_t kind,
                                 int32_t status, const uint8_t *bytes, int64_t length) {
	on_event(context, kind, status, bytes, length);
}
*/
import "C"

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime/debug"
	"sync"
	"unsafe"

	"github.com/BurstWhite/studyPal/core/internal/api"
)

func main() {}

var core struct {
	sync.Mutex
	handler http.Handler
	lastID  uint64
	running map[uint64]context.CancelFunc
}

//export SPStart
func SPStart(configJSON *C.char, host C.SPHostFunction) *C.char {
	var config api.Config
	if err := json.Unmarshal([]byte(C.GoString(configJSON)), &config); err != nil {
		return C.CString("配置无效：" + err.Error())
	}
	core.Lock()
	defer core.Unlock()
	if core.handler != nil {
		return C.CString("核心已经启动")
	}
	handler, err := api.New(config, &bridgeHost{call: host})
	if err != nil {
		return C.CString(err.Error())
	}
	core.handler = handler
	core.running = map[uint64]context.CancelFunc{}
	return nil
}

//export SPRequest
func SPRequest(method, path *C.char, body *C.uint8_t, bodyLength C.int64_t,
	caller unsafe.Pointer, onEvent C.SPEventFunction) C.uint64_t {
	ctx, cancel := context.WithCancel(context.Background())
	writer := &responseWriter{caller: caller, onEvent: onEvent, header: http.Header{}}

	var content []byte
	if body != nil && bodyLength > 0 {
		content = C.GoBytes(unsafe.Pointer(body), C.int(bodyLength))
	}
	request, err := http.NewRequestWithContext(ctx, C.GoString(method),
		"http://localhost"+C.GoString(path), bytes.NewReader(content))

	core.Lock()
	handler := core.handler
	core.lastID++
	id := core.lastID
	if handler != nil {
		core.running[id] = cancel
	}
	core.Unlock()

	go func() {
		defer func() {
			if cause := recover(); cause != nil {
				fmt.Printf("request failed: %v\n%s", cause, debug.Stack())
				writer.fail(http.StatusInternalServerError, "内部错误")
			}
			cancel()
			core.Lock()
			delete(core.running, id)
			core.Unlock()
			writer.end()
		}()
		switch {
		case handler == nil:
			writer.fail(http.StatusServiceUnavailable, "核心还没有启动")
		case err != nil:
			writer.fail(http.StatusBadRequest, err.Error())
		default:
			if len(content) > 0 {
				request.Header.Set("Content-Type", "application/json")
			}
			handler.ServeHTTP(writer, request)
		}
	}()
	return C.uint64_t(id)
}

//export SPCancel
func SPCancel(id C.uint64_t) {
	core.Lock()
	cancel := core.running[uint64(id)]
	core.Unlock()
	if cancel != nil {
		cancel()
	}
}

// responseWriter hands a response to the app piece by piece. A handler writes
// from one goroutine, so events never overlap.
type responseWriter struct {
	caller  unsafe.Pointer
	onEvent C.SPEventFunction
	header  http.Header
	started bool
}

func (w *responseWriter) send(kind, status int, data []byte) {
	var first *C.uint8_t
	if len(data) > 0 {
		first = (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(data)))
	}
	C.sp_send_event(w.onEvent, w.caller, C.int32_t(kind), C.int32_t(status), first, C.int64_t(len(data)))
}

func (w *responseWriter) Header() http.Header { return w.header }

func (w *responseWriter) WriteHeader(status int) {
	if !w.started {
		w.started = true
		w.send(C.SPEventHead, status, nil)
	}
}

func (w *responseWriter) Write(data []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	if len(data) > 0 {
		w.send(C.SPEventBody, 0, data)
	}
	return len(data), nil
}

// Flush has nothing to do: every write is delivered at once.
func (w *responseWriter) Flush() {}

// fail reports an error unless a response is already under way.
func (w *responseWriter) fail(status int, message string) {
	if w.started {
		return
	}
	w.WriteHeader(status)
	body, _ := json.Marshal(map[string]string{"error": message})
	_, _ = w.Write(body)
}

func (w *responseWriter) end() {
	w.WriteHeader(http.StatusOK)
	w.send(C.SPEventEnd, 0, nil)
}
