// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "encoding/json"
import "github.com/go-netcore/core/threading"

const (
	__json_content string = "application/json"
	__char_set string = "utf-8"
	__bad_request string = "json serialize error"
)

type JsonResultExecutor struct {
	_defaultContentType string
}

func (t *JsonResultExecutor) Ctor() {
	t._defaultContentType = __json_content
}

func (t *JsonResultExecutor) ExecuteAsync(context ActionContext, result *JsonResult) threading.Task {
	response := context.HttpContext().Get().Response()
	var r string
	if buffer, err := json.Marshal(result.Value().Get()); err == nil {
		r = string(buffer)
	} else {
		response.StatusCode().Set(500)
		r = __bad_request
	}
	return response.WriteAsync(r, result._contentType, __char_set,nil)
}
