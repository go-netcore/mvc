// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core/logging"
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

const (
	__err_message string = "parameter errors that need to be corrected"
	__bad_content string = "application/json"
	__param__err  string = "%s [%s] - %s%s - get request parameters error: %s"
)

type ParameterFactory func(http.IHttpContext, core.ParameterInfo) (any, error)

type ActionInvoker struct {
	_method     core.MethodInfo
	_descriptor ActionDescriptor
	_factory    ParameterFactory
	_activator  IControllerActivator
	_logger     logging.ILogger
}

func (t *ActionInvoker) Ctor() {}

func (t *ActionInvoker) Ctor_(d ActionDescriptor, m core.MethodInfo, f ParameterFactory, a IControllerActivator, logger logging.ILogger) {
	t._descriptor = d
	t._method = m
	t._factory = f
	t._activator = a
	t._logger = logger
}

func (t *ActionInvoker) InvokeAsync(ctx http.IHttpContext) (task threading.Task) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if t != nil && t._logger != nil {
				t._logger.Log(logging.ERROR, "action execution panic: %v", recovered)
			}
			task = writeJSONError(ctx, 500, "action execution failed", nil)
		}
	}()

	if ctx == nil {
		return threading.CompletedTask()
	}
	if t == nil || t._activator == nil || t._method == nil {
		t.logError("action invoker is not initialized")
		return writeJSONError(ctx, 500, "action invoker is not initialized", nil)
	}

	var parameter any
	if descriptorParameter := t._descriptor.Parameter(); descriptorParameter != nil {
		if t._factory == nil {
			t.logError("action invoker is not initialized")
			return writeJSONError(ctx, 500, "action invoker is not initialized", nil)
		}
		value, err := t._factory(ctx, descriptorParameter)
		if err != nil {
			err = classifyBindingError(err)
			if request := ctx.Request(); request != nil {
				t.logError(__param__err, request.Protocol().Get(), request.Method().Get(), request.Host().Get(), request.Path().Get(), err)
			} else {
				t.logError("get request parameters error: %v", err)
			}
			statusCode, canceled := bindingErrorStatus(err)
			if canceled || requestCanceled(ctx) {
				return ctx.Response().CompleteAsync()
			}
			return writeJSONError(ctx, statusCode, __err_message, []string{err.Error()})
		}
		parameter = value
	}

	var args []any
	if parameter != nil {
		args = []any{parameter}
	}
	controller := t._activator.Create(ctx, t._descriptor.ControllerType())
	released := false
	transferRelease := false
	release := func() {
		if released {
			return
		}
		released = true
		if releaser, ok := t._activator.(IControllerReleaser); ok {
			releaser.Release(ctx, controller)
		}
	}
	defer func() {
		if !transferRelease {
			release()
		}
	}()
	if isNilValue(controller) {
		t.logError("controller activator returned a nil controller [%s]", t._descriptor.ControllerType().FullName())
		return writeJSONError(ctx, 500, "controller activation failed", nil)
	}
	base, ok := controller.(IControllerBase)
	if !ok || base.HttpContext() == nil {
		t.logError("activated object [%T] does not implement IControllerBase", controller)
		return writeJSONError(ctx, 500, "controller activation failed", nil)
	}
	base.HttpContext().Set(ctx)

	returns := t._method.Call(controller, args)
	if len(returns) == 0 {
		return ctx.Response().CompleteAsync()
	}
	if t._descriptor.ReturnsError() {
		if returns[0] == nil {
			return ctx.Response().CompleteAsync()
		}
		if actionError, ok := returns[0].(error); ok && actionError != nil {
			t.logError("action [%s.%s] failed: %v", t._descriptor.ControllerType().FullName(), t._descriptor.Name(), actionError)
			return writeJSONError(ctx, 500, "action execution failed", nil)
		}
		return ctx.Response().CompleteAsync()
	}
	actionContext := ActionContext{_descriptor: &t._descriptor, _httpContext: ctx}
	if actionResult, ok := returns[0].(IActionResult); ok {
		if isNilValue(actionResult) {
			t.logError("action returned a nil IActionResult")
			return writeJSONError(ctx, 500, "action returned a nil result", nil)
		}
		task := actionResult.ExecuteResultAsync(actionContext)
		if task == nil {
			return threading.CompletedTask()
		}
		transferRelease = true
		return task.Finally(func(...any) { release() })
	}
	jsonResult := &JsonResult{}
	jsonResult.Ctor_(returns[0])
	resultTask := jsonResult.ExecuteResultAsync(actionContext)
	if resultTask == nil {
		return threading.CompletedTask()
	}
	transferRelease = true
	return resultTask.Finally(func(...any) { release() })
}

func (t *ActionInvoker) logError(format string, args ...any) {
	if t != nil && t._logger != nil {
		t._logger.Log(logging.ERROR, format, args...)
	}
}

type pError struct {
	Message string   `json:"message"`
	Detail  []string `json:"detail"`
}
