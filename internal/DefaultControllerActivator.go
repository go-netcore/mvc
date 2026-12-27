// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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
	controller, owned := t.CreateOwned(context, controllerType)
	if owned {
		addOwnedController(context, controller)
	}
	return controller
}

// CreateOwned 创建 Controller，并返回该实例是否由 MVC 持有。
// 由请求服务容器解析的实例由容器管理，已创建的独立实例由调用方负责释放。
func (t *DefaultControllerActivator) CreateOwned(context http.IHttpContext, controllerType core.Type) (any, bool) {
	if t._activator == nil || context == nil || controllerType == nil {
		return nil, false
	}
	services := context.RequestServices()
	if services == nil {
		return nil, false
	}
	provider := services.Get()
	if provider == nil {
		return nil, false
	}
	if resolved := provider.GetService(controllerType); resolved != nil {
		return resolved, false
	}
	controller := t._activator.CreateInstance(provider, controllerType)
	if controller == nil {
		return nil, false
	}
	return controller, true
}

// Release 释放 MVC 自行创建、未登记到请求 scope 的 Controller。
func (t *DefaultControllerActivator) Release(context http.IHttpContext, controller any) {
	if context == nil || controller == nil || !removeOwnedController(context, controller) {
		return
	}
	t.ReleaseOwned(controller)
}

// ReleaseOwned 释放由 MVC 自行创建的 Controller。
func (t *DefaultControllerActivator) ReleaseOwned(controller any) {
	if controller == nil {
		return
	}
	if disposable, ok := controller.(core.IDisposable); ok {
		disposable.Dispose()
	}
}

type ownedControllerSet struct {
	_mu      sync.Mutex
	_single  any
	_objects map[any]struct{}
}

const _owned_controllers_key = "__go_netcore_mvc_owned_controllers"

func addOwnedController(context http.IHttpContext, controller any) {
	if context == nil || controller == nil {
		return
	}
	existing, ok := context.GetItem(_owned_controllers_key)
	if !ok || existing == nil {
		context.SetItem(_owned_controllers_key, controller)
		return
	}
	if values, ok := existing.(*ownedControllerSet); ok {
		values.Add(controller)
		return
	}
	values := &ownedControllerSet{_single: existing}
	values.Add(controller)
	context.SetItem(_owned_controllers_key, values)
}

func removeOwnedController(context http.IHttpContext, controller any) bool {
	if context == nil || controller == nil {
		return false
	}
	existing, ok := context.GetItem(_owned_controllers_key)
	if !ok || existing == nil {
		return false
	}
	if values, ok := existing.(*ownedControllerSet); ok {
		return values.Remove(controller)
	}
	if existing != controller {
		return false
	}
	context.RemoveItem(_owned_controllers_key)
	return true
}

func (t *ownedControllerSet) Add(controller any) {
	if t == nil || controller == nil {
		return
	}
	t._mu.Lock()
	if t._objects == nil {
		if t._single == nil {
			t._single = controller
			t._mu.Unlock()
			return
		}
		if t._single == controller {
			t._mu.Unlock()
			return
		}
		t._objects = map[any]struct{}{
			t._single:  {},
			controller: {},
		}
		t._single = nil
		t._mu.Unlock()
		return
	}
	t._objects[controller] = struct{}{}
	t._mu.Unlock()
}

func (t *ownedControllerSet) Remove(controller any) bool {
	if t == nil || controller == nil {
		return false
	}
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._objects == nil {
		if t._single == nil || t._single != controller {
			return false
		}
		t._single = nil
		return true
	}
	if _, ok := t._objects[controller]; !ok {
		return false
	}
	delete(t._objects, controller)
	return true
}
