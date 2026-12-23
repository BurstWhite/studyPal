package main

/*
#include <stdlib.h>
#include "StudyPalCore.h"

static inline char *sp_host(SPHostFunction host, const char *name, const char *json) {
	return host(name, json);
}
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"unsafe"

	"github.com/BurstWhite/studyPal/core/internal/host"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// bridgeHost asks the app for system services through its callback.
type bridgeHost struct{ call C.SPHostFunction }

// ask runs one host function and decodes its result into reply, if given.
func (b *bridgeHost) ask(name string, argument, reply any) error {
	encoded, err := jsonx.Marshal(argument)
	if err != nil {
		return err
	}
	cName, cArgument := C.CString(name), C.CString(string(encoded))
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cArgument))
	cResult := C.sp_host(b.call, cName, cArgument)
	if cResult == nil {
		return errors.New("系统服务没有响应")
	}
	defer C.free(unsafe.Pointer(cResult))
	result := []byte(C.GoString(cResult))

	var failure struct {
		Error string `json:"error"`
		// CalendarResponse has an error field of its own, next to a code.
		Code string `json:"code"`
	}
	if err := json.Unmarshal(result, &failure); err != nil {
		return err
	}
	if failure.Error != "" && failure.Code == "" {
		return errors.New(failure.Error)
	}
	if reply == nil {
		return nil
	}
	return json.Unmarshal(result, reply)
}

type named struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

type address struct {
	URL string `json:"url"`
}

type optional struct {
	Value *string `json:"value"`
}

func (o optional) text() string {
	if o.Value == nil {
		return ""
	}
	return *o.Value
}

func (b *bridgeHost) Get(name string) (string, error) {
	var reply optional
	err := b.ask("secret.get", named{Name: name}, &reply)
	return reply.text(), err
}

func (b *bridgeHost) Set(name, value string) error {
	return b.ask("secret.set", named{Name: name, Value: value}, nil)
}

func (b *bridgeHost) Delete(name string) error {
	return b.ask("secret.delete", named{Name: name}, nil)
}

func (b *bridgeHost) Calendar(_ context.Context, request host.CalendarRequest) (reply host.CalendarResponse, err error) {
	err = b.ask("calendar", request, &reply)
	return reply, err
}

func (b *bridgeHost) OpenURL(url string) error { return b.ask("openURL", address{url}, nil) }

func (b *bridgeHost) Proxy(url string) string {
	var reply optional
	if err := b.ask("proxy", address{url}, &reply); err != nil {
		return ""
	}
	return reply.text()
}
