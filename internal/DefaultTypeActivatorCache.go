// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection/generic"
	"github.com/go-netcore/ginject"
)

type DefaultTypeActivatorCache struct {
	_factory func(core.Type) ginject.AnyFactory
	_cache   generic.ConcurrentDictionary[uint32, ginject.AnyFactory]
}

func (t *DefaultTypeActivatorCache) Ctor() {
	t._factory = func(typ core.Type) ginject.AnyFactory {
		return ginject.CreateFactory(typ)
	}
}

func (t *DefaultTypeActivatorCache) CreateInstance(services core.IServiceProvider, implementationType core.Type, args ...any) any {
	if services == nil || implementationType == nil {
		return nil
	}
	factory, _ := t._cache.GetOrAdd(implementationType.Guid(), t._factory(implementationType))
	if factory == nil {
		return nil
	}
	return factory(services, args...)
}
