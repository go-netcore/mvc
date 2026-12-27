// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
)

type ActionContext struct {
	_descriptor  *ActionDescriptor
	_httpContext http.IHttpContext
}

func (t ActionContext) Ctor() {}

func (t *ActionContext) Ctor_(context ActionContext) {
	t._httpContext = context._httpContext
	t._descriptor = context._descriptor
}

func (t *ActionContext) Ctor__(httpContext http.IHttpContext, descriptor *ActionDescriptor) {
	if httpContext == nil {
		panic("http context cannot be nil")
	}
	t._httpContext = httpContext
	t._descriptor = descriptor
}

// ActionHTTPContext 返回 ActionContext 内部的 HTTP 上下文，供 mvc 包避免热路径属性包装分配。
func ActionHTTPContext(context ActionContext) http.IHttpContext {
	return context._httpContext
}

// NewActionContext 是包内 ActionContext 的受控构造入口。
func NewActionContext(httpContext http.IHttpContext, descriptor *ActionDescriptor) ActionContext {
	context := ActionContext{}
	context.Ctor__(httpContext, descriptor)
	return context
}

func (t *ActionContext) ActionDescriptor() core.Property[*ActionDescriptor] {
	return core.PropertyFactory(func() *ActionDescriptor {
		return t._descriptor
	}, func(a *ActionDescriptor) {
		t._descriptor = a
	})
}

func (t *ActionContext) HttpContext() core.Property[http.IHttpContext] {
	return core.PropertyFactory(func() http.IHttpContext {
		return t._httpContext
	}, func(a http.IHttpContext) {
		t._httpContext = a
	})
}
