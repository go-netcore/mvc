// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core/threading"
)

type IActionInvoker interface {
	//InvokeAsync 异步执行http请求的Controller方法
	InvokeAsync(context http.IHttpContext) threading.Task
}
