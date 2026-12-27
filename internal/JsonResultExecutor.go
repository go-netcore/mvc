// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "encoding/json"
import "github.com/go-netcore/core/threading"

const (
	__json_content string = "application/json"
	__char_set     string = "utf-8"
	__bad_request  string = "json serialize error"
)

type JsonResultExecutor struct {
	_defaultContentType string
}

func (t *JsonResultExecutor) Ctor() {
	t._defaultContentType = __json_content
}

func (t *JsonResultExecutor) ExecuteAsync(context ActionContext, result *JsonResult) threading.Task {
	ctx := context._httpContext
	if ctx == nil || ctx.Response() == nil {
		return threading.CompletedTask()
	}
	if result == nil {
		return writeJSONError(ctx, 500, __bad_request, nil)
	}
	response := ctx.Response()
	buffer, err := json.Marshal(result._value)
	if err != nil {
		return writeJSONError(ctx, 500, __bad_request, nil)
	}
	if response.HasStarted() {
		return response.CompleteAsync()
	}
	if result._statusCode > 0 {
		response.StatusCode().Set(result._statusCode)
	} else if response.StatusCode().Get() <= 0 {
		response.StatusCode().Set(200)
	}
	contentType := result._contentType
	if contentType == "" {
		contentType = t._defaultContentType
	}
	if contentType == "" {
		contentType = __json_content
	}
	return response.WriteAsync(string(buffer), contentType, __char_set, requestCancellationToken(ctx))
}
