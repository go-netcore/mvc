// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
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
	ctx := context.HttpContext().Get()
	if ctx == nil || ctx.Response() == nil {
		return threading.CompletedTask()
	}
	if result == nil {
		return writeJSONError(ctx, 500, __bad_request, nil)
	}
	response := ctx.Response()
	buffer, err := json.Marshal(result.Value().Get())
	if err != nil {
		return writeJSONError(ctx, 500, __bad_request, nil)
	}
	if !response.HasStarted() {
		statusCode := result._statusCode
		if statusCode <= 0 {
			statusCode = 200
		}
		response.StatusCode().Set(statusCode)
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
