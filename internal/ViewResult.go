// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core/threading"

type ViewResult struct {
	_statusCode  int
	_contentType string
	_view        string
	_data        any
}

func (t *ViewResult) Ctor() {
	// 0 表示未显式指定状态码，执行时保留 Controller 已设置的值。
	t._statusCode = 0
	t._contentType = __html_content
}
func (t *ViewResult) Ctor4View(view string) {
	t.Ctor()
	t._view = view
}

func (t *ViewResult) Ctor4Data(view string, data any) {
	t.Ctor4View(view)
	t._data = data
}

func (t *ViewResult) ExecuteResultAsync(context ActionContext) threading.Task {
	if task, ok := ExecuteAsync(context, t); ok {
		if task == nil {
			return writeViewError(context._httpContext, 500, "view executor returned a nil task")
		}
		return task
	}
	return writeViewError(context._httpContext, 500, "view executor is not registered")
}

func (t *ViewResult) ExecuteResult(context ActionContext) {
	t.ExecuteResultAsync(context).Wait()
}
