// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core/collection/generic"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/logging"
)

type ActionInvokerFactory struct {
	_activator       IControllerActivator
	_parameterPolicy *ParameterPolicy
	_cache           generic.ConcurrentDictionary[string, IActionInvoker]
	_logger          logging.ILogger[ActionInvokerFactory]
}

func (t *ActionInvokerFactory) Ctor() {}

func (t *ActionInvokerFactory) Ctor_(activator IControllerActivator, policy *ParameterPolicy, logger *logging.Logger[ActionInvokerFactory]) {
	t._activator = activator
	t._parameterPolicy = policy
	t._logger = logger
}

func (t *ActionInvokerFactory) CreateInvoker(context http.IHttpContext, descriptor *ActionDescriptor) IActionInvoker {
	if descriptor == nil || descriptor.ControllerType() == nil {
		if t._logger != nil {
			t._logger.Log(logging.ERROR, "cannot create an action invoker without an action descriptor")
		}
		return nil
	}
	key := descriptor.Id()
	if key == "" {
		key = descriptor.ControllerType().FullName() + "." + descriptor.Name()
	}
	if invoker, ok := t._cache.TryGet(key); ok {
		return invoker
	}
	method, ok := descriptor.ControllerType().GetMethod(descriptor.Name())
	if !ok {
		if t._logger != nil {
			t._logger.Log(logging.ERROR, "not found action in controller [%s]", descriptor.ControllerType().FullName())
		}
		return nil
	}
	if t._parameterPolicy == nil {
		if t._logger != nil {
			t._logger.Log(logging.ERROR, "parameter policy is not initialized")
		}
		return nil
	}
	p := context.RequestServices().Get()
	invoker := &ActionInvoker{}
	invoker.Ctor_(*descriptor, method, t._parameterPolicy.Create, t._activator, ginject.GetRequiredService[*logging.Logger[ActionInvoker]](p))
	actual, _ := t._cache.GetOrAdd(key, invoker)
	return actual
}
