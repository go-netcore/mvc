// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
)

type DefaultControllerActivator struct {
	_activator *DefaultTypeActivatorCache
}

func (t *DefaultControllerActivator) Ctor() {}

func (t *DefaultControllerActivator) Ctor_(activator *DefaultTypeActivatorCache) {
	t._activator = activator
}

func (t *DefaultControllerActivator) Create(context http.IHttpContext, controllerType core.Type) any {
	if t._activator == nil || context == nil || controllerType == nil {
		return nil
	}
	services := context.RequestServices()
	if services == nil || services.Get() == nil {
		return nil
	}
	provider := services.Get()
	if resolved := provider.GetService(controllerType); resolved != nil {
		return resolved
	}
	controller := t._activator.CreateInstance(provider, controllerType)
	if controller != nil {
		ownedControllers(context).Add(controller)
	}
	return controller
}

// Release 关闭 MVC 自行创建、未登记到请求 scope 的 Controller。
func (t *DefaultControllerActivator) Release(context http.IHttpContext, controller any) {
	if context == nil || controller == nil || !ownedControllers(context).Remove(controller) {
		return
	}
	if closer, ok := controller.(interface{ Close() error }); ok {
		_ = closer.Close()
		return
	}
	if disposer, ok := controller.(interface{ Dispose() }); ok {
		disposer.Dispose()
	}
}

type ownedControllerSet struct {
	_mu      sync.Mutex
	_objects map[any]struct{}
}

const _owned_controllers_key = "__go_netcore_mvc_owned_controllers"

func ownedControllers(context http.IHttpContext) *ownedControllerSet {
	if existing, ok := context.GetItem(_owned_controllers_key); ok {
		if values, ok := existing.(*ownedControllerSet); ok {
			return values
		}
	}
	values := &ownedControllerSet{_objects: make(map[any]struct{})}
	context.SetItem(_owned_controllers_key, values)
	return values
}

func (t *ownedControllerSet) Add(controller any) {
	if t == nil || controller == nil {
		return
	}
	t._mu.Lock()
	t._objects[controller] = struct{}{}
	t._mu.Unlock()
}

func (t *ownedControllerSet) Remove(controller any) bool {
	if t == nil || controller == nil {
		return false
	}
	t._mu.Lock()
	defer t._mu.Unlock()
	if _, ok := t._objects[controller]; !ok {
		return false
	}
	delete(t._objects, controller)
	return true
}
