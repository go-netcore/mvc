// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type JsonResult struct {
	_statusCode  int
	_contentType string
	_executor    *JsonResultExecutor
	_value       any
}

func (t *JsonResult) Ctor() {
	t._statusCode = 200
	t._contentType = __json_content
	t._executor = &JsonResultExecutor{_defaultContentType: __json_content}
}

func (t *JsonResult) Ctor_(value any) {
	t.Ctor()
	t._value = value
}

func (t *JsonResult) ContentType() core.Property[string] {
	return core.PropertyFactory(func() string {
		return t._contentType
	}, func(s string) {
		t._contentType = s
	})
}

func (t *JsonResult) Value() core.Property[any] {
	return core.PropertyFactory(func() any {
		return t._value
	}, func(v any) {
		t._value = v
	})
}

func (t *JsonResult) ExecuteResultAsync(context ActionContext) threading.Task {
	if t._executor == nil {
		t._executor = &JsonResultExecutor{_defaultContentType: __json_content}
	}
	return executeWithProvider(context, t, t._executor.ExecuteAsync)
}

func (t *JsonResult) ExecuteResult(context ActionContext) {
	t.ExecuteResultAsync(context).Wait()
}
