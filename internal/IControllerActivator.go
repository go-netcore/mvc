// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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

// IControllerOwnershipActivator 是可选扩展接口，用于把 Controller 的创建与
// 实例归属直接传给调用方，避免在请求上下文中维护归属集合。
type IControllerOwnershipActivator interface {
	CreateOwned(context http.IHttpContext, controllerType core.Type) (controller any, owned bool)
	ReleaseOwned(controller any)
}
