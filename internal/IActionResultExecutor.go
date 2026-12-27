// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
)

type IActionResultExecutor[TResult IActionResult] interface {
	ExecuteAsync(ActionContext, TResult) threading.Task
}

func ExecuteAsync[T IActionResult](context ActionContext, result T) (threading.Task, bool) {
	ctx := context._httpContext
	if ctx == nil {
		return nil, false
	}
	services := ctx.RequestServices().Get()
	if services == nil {
		return nil, false
	}
	if provider, ok := ginject.GetService[IActionResultExecutor[T]](services); ok && provider != nil {
		return provider.ExecuteAsync(context, result), ok
	}
	return nil, false
}
