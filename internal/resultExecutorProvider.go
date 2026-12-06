// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

// IResultExecutorProvider 允许公开 MVC 层把内置结果的执行委派给请求 scope 中的 executor。
type IResultExecutorProvider interface {
	ExecuteAsync(ActionContext, any) threading.Task
}

func executeWithProvider[TResult any](context ActionContext, result TResult, fallback func(ActionContext, TResult) threading.Task) threading.Task {
	ctx := context.HttpContext().Get()
	if ctx != nil {
		if services := ctx.RequestServices().Get(); services != nil {
			if provider, ok := services.GetService(core.TypeOf[IResultExecutorProvider]()).(IResultExecutorProvider); ok && provider != nil {
				if task := provider.ExecuteAsync(context, result); task != nil {
					return task
				}
			}
		}
	}
	if fallback == nil {
		return threading.CompletedTask()
	}
	return fallback(context, result)
}
