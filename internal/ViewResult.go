// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core/threading"

type ViewResult struct {
	_statusCode  int
	_contentType string
	_executor    *ViewResultExecutor
	_view        string
	_data        any
}

func (t *ViewResult) Ctor() {
	t._statusCode = 200
	t._contentType = __html_content
	t._executor = &ViewResultExecutor{_defaultContentType: __html_content}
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
	if t._executor == nil {
		t._executor = &ViewResultExecutor{_defaultContentType: __html_content}
	}
	return executeWithProvider(context, t, t._executor.ExecuteAsync)
}

func (t *ViewResult) ExecuteResult(context ActionContext) {
	t.ExecuteResultAsync(context).Wait()
}
