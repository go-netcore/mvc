// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/abs/http"

type IActionInvokerFactory interface {
	//CreateInvoker 根据方法描述实例，创建Controller方法执行器
	CreateInvoker(http.IHttpContext, *ActionDescriptor) IActionInvoker
}
