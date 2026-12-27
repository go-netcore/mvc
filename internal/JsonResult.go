// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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

var __default_json_executor = &JsonResultExecutor{_defaultContentType: __json_content}

func (t *JsonResult) Ctor() {
	// 0 表示未显式指定状态码，执行时保留 Controller 已设置的值。
	t._statusCode = 0
	t._contentType = __json_content
	t._executor = __default_json_executor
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
		t._executor = __default_json_executor
	}
	if task, ok := ExecuteAsync(context, t); ok && task != nil {
		return task
	}
	return t._executor.ExecuteAsync(context, t)
}

func (t *JsonResult) ExecuteResult(context ActionContext) {
	t.ExecuteResultAsync(context).Wait()
}
