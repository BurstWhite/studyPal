// The C interface between the SwiftUI app and studyPal's Go core.
//
// The core is an HTTP API served inside the process: requests go through
// SPRequest instead of a socket, so there is no port to protect and nothing
// that breaks when iOS suspends the app.

#ifndef STUDYPAL_CORE_H
#define STUDYPAL_CORE_H

#include <stdint.h>

// Runs a host function for the core and returns its JSON result, allocated with
// malloc; the core frees it. Called on background threads, and may block.
//
//   secret.get    {name}          -> {value: string | null}
//   secret.set    {name, value}   -> {}
//   secret.delete {name}          -> {}
//   calendar      CalendarRequest -> CalendarResponse (core/internal/host)
//   openURL       {url}           -> {}
//   proxy         {url}           -> {value: string | null}
//
// Any of them may return {"error": message} instead.
typedef char *(*SPHostFunction)(const char *name, const char *json);

enum {
  SPEventHead = 0, // the response's status is known; sent once
  SPEventBody = 1, // a piece of the body, in order
  SPEventEnd = 2,  // always sent, exactly once, as the last event
};

// Receives a response. Called on background threads, one call at a time per
// request. `status` is set for SPEventHead only; `bytes` is valid during the
// call only.
typedef void (*SPEventFunction)(void *context, int32_t kind, int32_t status,
                                const uint8_t *bytes, int64_t length);

#ifndef SP_TYPES_ONLY

// Opens the database and prepares the API. Call once, before any request.
// Returns NULL on success, or a message allocated with malloc.
//
// configJSON: {databasePath, supportDir, version, builtAt, desktop, appPath}
char *SPStart(const char *configJSON, SPHostFunction host);

// Starts a request and returns its id at once. `path` includes the query. The
// body is copied; pass NULL and 0 for none.
uint64_t SPRequest(const char *method, const char *path, const uint8_t *body,
                   int64_t bodyLength, void *context, SPEventFunction onEvent);

// Cancels a running request, as closing the connection would. SPEventEnd still
// follows. Unknown and finished ids are ignored.
void SPCancel(uint64_t request);

#endif
#endif
