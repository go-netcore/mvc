// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"strings"
)

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/logging"
)

const (
	__has_controller string = "%c[1;40;32mmapping controllers to endpoint - ok%c[0m"
	__non_controller string = "%c[1;40;31mhas MVC component but not found any controller%c[0m"
)

type ControllerActionEndpointFactory struct {
	_factory IActionInvokerFactory
	_logger  logging.ILogger
}

func (t *ControllerActionEndpointFactory) Ctor() {}

func (t *ControllerActionEndpointFactory) Ctor_(factory IActionInvokerFactory, logger logging.ILogger) {
	t._factory = factory
	t._logger = logger
}

func (t *ControllerActionEndpointFactory) Create(route string, factory EndpointFactory, descriptors collection.List[*ActionDescriptor]) {
	descriptors.ForEach(func(_ int, des *ActionDescriptor) {
		if des == nil {
			if t._logger != nil {
				t._logger.Log(logging.ERROR, "cannot map a nil action descriptor")
			}
			return
		}
		if des._view {
			path := strings.ToLower(joinRoutePath(des.Group(), des.ControllerRouteName(), des.Path()))
			des._explorerIgnore = true
			factory(path+".html", t.CreateRequestHandler, des, des.Method())
			factory(path, t.CreateRequestHandler, des, des.Method())
		} else {
			path := joinRoutePath(route, des.Group(), des.ControllerRouteName(), des.Path())
			factory(path, t.CreateRequestHandler, des, des.Method())
		}
	})
}

func (t *ControllerActionEndpointFactory) CreateRequestHandler(factory AppFactory) http.RequestHandler {
	app := factory(t._factory.CreateInvoker)
	if app != nil {
		return app.Build()
	}
	return nil
}
