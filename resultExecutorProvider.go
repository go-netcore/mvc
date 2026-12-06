// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/mvc/internal"
)

type resultExecutorProvider struct{}

func (t *resultExecutorProvider) ExecuteAsync(context ActionContext, result any) threading.Task {
	ctx := context.HttpContext().Get()
	if ctx == nil || ctx.RequestServices().Get() == nil {
		return nil
	}
	services := ctx.RequestServices().Get()
	switch value := result.(type) {
	case *internal.JsonResult:
		if executor, ok := ginject.GetService[IActionResultExecutor[*internal.JsonResult]](services); ok && executor != nil {
			return executor.ExecuteAsync(context, value)
		}
	case *internal.ViewResult:
		if executor, ok := ginject.GetService[IActionResultExecutor[*internal.ViewResult]](services); ok && executor != nil {
			return executor.ExecuteAsync(context, value)
		}
	}
	return nil
}
