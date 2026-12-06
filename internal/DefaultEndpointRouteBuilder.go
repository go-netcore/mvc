// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"fmt"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	absrouting "github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/routing"
)

type DefaultEndpointRouteBuilder struct {
	*routing.EndpointRouteBuilder
	_app http.IApplicationBuilder
	_typ core.Type
}

func (t *DefaultEndpointRouteBuilder) Ctor() {}

func (t *DefaultEndpointRouteBuilder) Ctor_(app http.IApplicationBuilder) {
	t.EndpointRouteBuilder = core.New[*routing.EndpointRouteBuilder](app)
	t._app = app
}

func (t *DefaultEndpointRouteBuilder) MapControllers() {
	t.MapControllersRoute("")
}
func (t *DefaultEndpointRouteBuilder) MapControllersRoute(route string) {
	route = joinRoutePath(route)
	if route == "/" {
		route = ""
	}
	factory := ginject.GetRequiredService[IControllerActionEndpointFactory](t.ServiceProvider())
	builder := ginject.GetRequiredService[IControllerBuilder](t.ServiceProvider())
	factory.Create(route, t._map, builder.Build())
}

func (t *DefaultEndpointRouteBuilder) _map(path string, factory RequestHandlerFactory, des *ActionDescriptor, method methods.HttpMethod) {
	if factory == nil {
		panic("DefaultEndpointRouteBuilder: request handler factory cannot be nil")
	}
	if des == nil {
		panic("DefaultEndpointRouteBuilder: action descriptor cannot be nil")
	}
	sources, ok := t.DataSources().(*routing.EndpointDataSource)
	if !ok {
		panic("DefaultEndpointRouteBuilder: IEndpointDataSource must be *routing.EndpointDataSource")
	}
	path = normalizeEndpointPath(path)
	metadata := newEndpointMetadata(path, des)
	addEndpoint(sources, path, factory(func(f InvokerFactory) http.IApplicationBuilder {
		app := t.CreateApplicationBuilder()
		app.Run(func(context http.IHttpContext) threading.Task {
			if f == nil {
				context.Response().StatusCode().Set(500)
				return context.Response().CompleteAsync()
			}
			invoker := f(context, des)
			if invoker == nil {
				context.Response().StatusCode().Set(500)
				return context.Response().CompleteAsync()
			}
			return invoker.InvokeAsync(context)
		})
		return app
	}), method, metadata, des)
}

func addEndpoint(sources *routing.EndpointDataSource, path string, handler http.RequestHandler, method methods.HttpMethod, metadata *EndpointMetadataCollection, descriptor *ActionDescriptor) {
	if sources == nil {
		panic("DefaultEndpointRouteBuilder: endpoint data source cannot be nil")
	}
	if handler == nil {
		panic("DefaultEndpointRouteBuilder: request handler cannot be nil")
	}
	path = normalizeEndpointPath(path)
	if existing, ok := sources.TryGetEndpoint(method, path); ok {
		action := "an unknown action"
		if descriptor != nil {
			action = descriptor.FullName()
		}
		panic(fmt.Sprintf("duplicate MVC endpoint %s %s: %s conflicts with %s", method, path, action, endpointActionName(existing)))
	}
	sources.AddRequestHandler(path, handler, method, metadata)
}

func newEndpointMetadata(path string, des *ActionDescriptor) *EndpointMetadataCollection {
	path = normalizeEndpointPath(path)
	metadata := core.New[*EndpointMetadataCollection]()
	metadata.Set(path, des.AuthorizationType())
	metadata.Set(path, des.AuthorizationPolicy())
	metadata.Set("__cors_metadata", core.New[*CorsMetaData](des.CorsPolicy()))
	metadata.Set("__api_explorer_settings", des)
	metadata.Set("__action_descriptor", des)
	return metadata
}

func endpointActionName(endpoint absrouting.IEndpoint) string {
	if endpoint == nil {
		return "an unknown endpoint"
	}
	if metadata := endpoint.Metadata(); metadata != nil {
		if values := metadata.Get("__action_descriptor"); len(values) > 0 {
			if descriptor, ok := values[0].(*ActionDescriptor); ok && descriptor != nil {
				return descriptor.FullName()
			}
		}
	}
	if endpoint.DisplayName() != "" {
		return endpoint.DisplayName()
	}
	return "an unknown endpoint"
}
