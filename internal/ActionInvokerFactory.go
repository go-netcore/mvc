// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core/collection/generic"
	"github.com/go-netcore/core/logging"
)

type ActionInvokerFactory struct {
	_activator			IControllerActivator
	_parameterPolicy	*ParameterPolicy
	_cache				generic.ConcurrentDictionary[string, IActionInvoker]
	_logger				logging.ILogger
}

func (t *ActionInvokerFactory) Ctor() {}

func (t *ActionInvokerFactory) Ctor_(activator IControllerActivator, policy *ParameterPolicy, logger logging.ILogger) {
	t._activator = activator
	t._parameterPolicy = policy
	t._logger = logger
}

func (t *ActionInvokerFactory) CreateInvoker(context http.IHttpContext, descriptor *ActionDescriptor) IActionInvoker {
	if method, ok := descriptor.ControllerType().GetMethod(descriptor.Name()); ok {
		uri := context.Request().Path().Get()
		if v, ok := t._cache.TryGet(uri); ok {
			return v
		} else {
			invoker := &ActionInvoker{}
			invoker.Ctor_(*descriptor, method, t._parameterPolicy.Create, t._activator, t._logger)
			t._cache.TryAdd(uri, invoker)
			return invoker
		}
		return nil
	}
	panic("not found action in controller [" + descriptor.ControllerType().FullName() + "]")
}
