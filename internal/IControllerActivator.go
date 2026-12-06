// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
)

type IControllerActivator interface {
	Create(context http.IHttpContext, controllerType core.Type) any
}

// IControllerReleaser 由激活器选择性实现，用于释放 MVC 自行创建且不受请求 scope 管理的实例。
type IControllerReleaser interface {
	Release(context http.IHttpContext, controller any)
}
