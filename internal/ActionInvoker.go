// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"reflect"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/logging"
)

const (
	__err_message string = "parameter errors that need to be corrected"
	__bad_content string = "application/json"
	__param__err  string = "%s [%s] - %s%s - get request parameters error: %s"
)

type ParameterFactory func(http.IHttpContext, core.ParameterInfo) (any, error)

type ActionInvoker struct {
	_method             core.MethodInfo
	_reflectMethod      reflect.Method
	_descriptor         ActionDescriptor
	_factory            ParameterFactory
	_activator          IControllerActivator
	_ownershipActivator IControllerOwnershipActivator
	_releaser           IControllerReleaser
	_logger             logging.ILogger[ActionInvoker]
}

func (t *ActionInvoker) Ctor() {}

func (t *ActionInvoker) Ctor_(d ActionDescriptor, m core.MethodInfo, f ParameterFactory, a IControllerActivator, logger *logging.Logger[ActionInvoker]) {
	t._descriptor = d
	t._method = m
	if m != nil {
		t._reflectMethod = m.RuntimeMethodHandle()
	}
	t._factory = f
	t._activator = a
	if ownership, ok := a.(IControllerOwnershipActivator); ok {
		t._ownershipActivator = ownership
	}
	if releaser, ok := a.(IControllerReleaser); ok {
		t._releaser = releaser
	}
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
	cleanupFormFiles := true
	defer func() {
		if cleanupFormFiles {
			t.releaseRequestFormFiles(ctx)
		}
	}()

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
				response := ctx.Response()
				if response == nil {
					return threading.CompletedTask()
				}
				if !response.HasStarted() {
					response.StatusCode().Set(499)
				}
				return response.CompleteAsync()
			}
			return writeJSONError(ctx, statusCode, __err_message, []string{err.Error()})
		}
		parameter = value
	}

	controller, owned := t.createController(ctx, t._descriptor.ControllerType())
	guard := actionControllerGuard{_invoker: t, _context: ctx, _controller: controller, _owned: owned}
	defer guard.Release()
	if isNilValue(controller) {
		t.logError("controller activator returned a nil controller [%s]", t._descriptor.ControllerType().FullName())
		return writeJSONError(ctx, 500, "controller activation failed", nil)
	}
	base, ok := controller.(IControllerBase)
	if !ok {
		t.logError("activated object [%T] does not implement IControllerBase", controller)
		return writeJSONError(ctx, 500, "controller activation failed", nil)
	}
	contextProperty := base.HttpContext()
	if contextProperty == nil {
		t.logError("activated object [%T] does not implement IControllerBase", controller)
		return writeJSONError(ctx, 500, "controller activation failed", nil)
	}
	contextProperty.Set(ctx)

	returnValue, hasResult := t.callAction(controller, parameter)
	if !hasResult {
		return ctx.Response().CompleteAsync()
	}
	if t._descriptor.ReturnsError() {
		if returnValue == nil {
			return ctx.Response().CompleteAsync()
		}
		if actionError, ok := returnValue.(error); ok && actionError != nil {
			t.logError("action [%s.%s] failed: %v", t._descriptor.ControllerType().FullName(), t._descriptor.Name(), actionError)
			return writeJSONError(ctx, 500, "action execution failed", nil)
		}
		return ctx.Response().CompleteAsync()
	}
	actionContext := ActionContext{
		_descriptor:  &t._descriptor,
		_httpContext: ctx,
	}
	if actionResult, ok := returnValue.(IActionResult); ok {
		if isNilValue(actionResult) {
			t.logError("action returned a nil IActionResult")
			return writeJSONError(ctx, 500, "action returned a nil result", nil)
		}
		task := actionResult.ExecuteResultAsync(actionContext)
		if task == nil {
			return threading.CompletedTask()
		}
		if task.IsCompleted() || task.IsCanceled() {
			return task
		}
		guard._released = true
		cleanupFormFiles = false
		return task.Finally(func(...any) {
			defer t.releaseRequestFormFiles(ctx)
			t.releaseController(ctx, controller, owned)
		})
	}
	jsonResult := &JsonResult{}
	jsonResult.Ctor_(returnValue)
	resultTask := jsonResult.ExecuteResultAsync(actionContext)
	if resultTask == nil {
		return threading.CompletedTask()
	}
	if resultTask.IsCompleted() || resultTask.IsCanceled() {
		return resultTask
	}
	guard._released = true
	cleanupFormFiles = false
	return resultTask.Finally(func(...any) {
		defer t.releaseRequestFormFiles(ctx)
		t.releaseController(ctx, controller, owned)
	})
}

func (t *ActionInvoker) createController(ctx http.IHttpContext, controllerType core.Type) (any, bool) {
	if t._ownershipActivator != nil {
		return t._ownershipActivator.CreateOwned(ctx, controllerType)
	}
	return t._activator.Create(ctx, controllerType), true
}

func (t *ActionInvoker) callAction(controller, parameter any) (any, bool) {
	if t._reflectMethod.Func.IsValid() {
		var values []reflect.Value
		if parameter == nil {
			values = t._reflectMethod.Func.Call([]reflect.Value{reflect.ValueOf(controller)})
		} else {
			values = t._reflectMethod.Func.Call([]reflect.Value{reflect.ValueOf(controller), reflect.ValueOf(parameter)})
		}
		if len(values) == 0 {
			return nil, false
		}
		return values[0].Interface(), true
	}
	var args []any
	if parameter != nil {
		args = []any{parameter}
	}
	returns := t._method.Call(controller, args)
	if len(returns) == 0 {
		return nil, false
	}
	return returns[0], true
}

func (t *ActionInvoker) releaseController(ctx http.IHttpContext, controller any, owned bool) {
	if t == nil || !owned {
		return
	}
	if t._ownershipActivator != nil {
		t._ownershipActivator.ReleaseOwned(controller)
		return
	}
	if t._releaser != nil {
		t._releaser.Release(ctx, controller)
	}
}

func (t *ActionInvoker) releaseRequestFormFiles(ctx http.IHttpContext) {
	if err := releaseRequestFormFiles(ctx); err != nil && t != nil && t._logger != nil {
		t._logger.Warning("release multipart form files failed: %v", err)
	}
}

type actionControllerGuard struct {
	_invoker    *ActionInvoker
	_context    http.IHttpContext
	_controller any
	_owned      bool
	_released   bool
}

func (t *actionControllerGuard) Release() {
	if t == nil || t._released {
		return
	}
	t._released = true
	t._invoker.releaseController(t._context, t._controller, t._owned)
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
