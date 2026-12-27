// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core/collection"
)

type InvokerFactory func(http.IHttpContext, *ActionDescriptor) IActionInvoker
type AppFactory func(factory InvokerFactory) http.IApplicationBuilder
type RequestHandlerFactory func(factory AppFactory) http.RequestHandler
type EndpointFactory func(string, RequestHandlerFactory, *ActionDescriptor, methods.HttpMethod)

type IControllerActionEndpointFactory interface {
	Create(route string, factory EndpointFactory, list collection.List[*ActionDescriptor])
}
