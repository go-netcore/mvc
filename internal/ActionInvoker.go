// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"encoding/json"
	"github.com/go-netcore/core/logging"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

const (
	__err_message	string = "parameter errors that need to be corrected"
	__bad_content	string = "application/json"
	__param__err	string = "%s [%s] - %s%s - get request parameters error: %s"
)

type ParameterFactory func(http.IHttpContext, core.ParameterInfo) (any, error)

type ActionInvoker struct {
	_method				core.MethodInfo
	_descriptor			ActionDescriptor
	_factory			ParameterFactory
	_activator			IControllerActivator
	_logger				logging.ILogger
}

func (t *ActionInvoker) Ctor() {}

func (t *ActionInvoker) Ctor_(d ActionDescriptor, m core.MethodInfo, f ParameterFactory, a IControllerActivator, logger logging.ILogger) {
	t._descriptor = d
	t._method = m
	t._factory = f
	t._activator = a
	t._logger = logger
}

func (t *ActionInvoker) InvokeAsync(ctx http.IHttpContext) threading.Task {
	if parameter, err := t._factory(ctx, t._descriptor.Parameter()); err == nil {
		var args []any
		if parameter == nil {
			args = make([]any, 0)
		} else {
			args = []any{parameter}
		}
		ctr := t._activator.Create(ctx, t._descriptor.ControllerType())
		ctr.(IControllerBase).HttpContext().Set(ctx)
		returns := t._method.Call(ctr, args)
		if len(returns) == 0 {
			return ctx.Response().CompleteAsync()
		}
		ac := ActionContext{ _descriptor: &t._descriptor, _httpContext: ctx }
		if ar, ok := returns[0].(IActionResult); ok {
			return ar.ExecuteResultAsync(ac)
		} else {
			jr := &JsonResult{}
			jr.Ctor_(returns[0])
			return jr.ExecuteResultAsync(ac)
		}
	} else {
		r := ctx.Request()
		t._logger.Log(logging.ERROR, __param__err, r.Protocol().Get(), r.Method().Get(), r.Host().Get(), r.Path().Get(), err)
		ctx.Response().StatusCode().Set(400)
		buff, _ := json.Marshal(&pError{__err_message, []string{err.Error()}})
		return ctx.Response().WriteAsync(string(buff), __bad_content, "utf-8", nil)
	}
}

type pError struct {
	Message string   `json:"message"`
	Detail  []string `json:"detail"`
}
