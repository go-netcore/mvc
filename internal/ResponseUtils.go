// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"encoding/json"
	"reflect"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core/threading"
)

func writeJSONError(ctx http.IHttpContext, statusCode int, message string, detail []string) threading.Task {
	if ctx == nil || ctx.Response() == nil {
		return threading.CompletedTask()
	}
	response := ctx.Response()
	if response.HasStarted() {
		return response.CompleteAsync()
	}
	response.StatusCode().Set(statusCode)
	buffer, err := json.Marshal(&pError{Message: message, Detail: detail})
	if err != nil {
		buffer = []byte(`{"message":"action execution failed","detail":[]}`)
	}
	return response.WriteAsync(string(buffer), __bad_content, "utf-8", requestCancellationToken(ctx))
}

func isNilValue(value any) bool {
	if value == nil {
		return true
	}
	kind := reflect.ValueOf(value).Kind()
	switch kind {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return reflect.ValueOf(value).IsNil()
	default:
		return false
	}
}
