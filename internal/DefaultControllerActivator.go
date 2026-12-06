// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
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
	return t._activator.CreateInstance(context.RequestServices().Get(), controllerType)
}
