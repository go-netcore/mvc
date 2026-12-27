// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"fmt"
	"strings"
	"sync"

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
}

type endpointApplicationBuilder struct {
	http.IApplicationBuilder
	handler http.RequestHandler
}

func (t *endpointApplicationBuilder) Build() http.RequestHandler {
	return t.handler
}

func (t *DefaultEndpointRouteBuilder) Ctor() {}

func (t *DefaultEndpointRouteBuilder) Ctor_(app http.IApplicationBuilder) {
	t.EndpointRouteBuilder = core.New[*routing.EndpointRouteBuilder](app)
	t._app = t.CreateApplicationBuilder()
}

func (t *DefaultEndpointRouteBuilder) MapControllers() routing.IEndpointFilterBuilder {
	return t.MapControllersRoute("")
}

func (t *DefaultEndpointRouteBuilder) MapControllersRoute(route string) routing.IEndpointFilterBuilder {
	route = joinRoutePath(route)
	if route == "/" {
		route = ""
	}
	filters := core.New[*routing.EndpointFilterBuilder](t.ServiceProvider())
	t.mapControllersRoute(route, filters)
	return filters
}

func (t *DefaultEndpointRouteBuilder) mapControllersRoute(route string, filters *routing.EndpointFilterBuilder) {
	factory := ginject.GetRequiredService[IControllerActionEndpointFactory](t.ServiceProvider())
	builder := ginject.GetRequiredService[IControllerBuilder](t.ServiceProvider())
	factory.Create(route, func(path string, handlerFactory RequestHandlerFactory, des *ActionDescriptor, method methods.HttpMethod) {
		metadata := t.newEndpointMetadata(des)
		if filters != nil {
			if collection := filters.Collection(); collection != nil {
				metadata.Set("__endpoint_filters", collection)
			}
		}
		t._mapWithMetadata(path, handlerFactory, des, method, metadata)
	}, builder.Build())
}

func (t *DefaultEndpointRouteBuilder) _map(path string, factory RequestHandlerFactory, des *ActionDescriptor, method methods.HttpMethod) {
	t._mapWithMetadata(path, factory, des, method, t.newEndpointMetadata(des))
}

func (t *DefaultEndpointRouteBuilder) _mapWithMetadata(path string, factory RequestHandlerFactory, des *ActionDescriptor, method methods.HttpMethod, metadata *EndpointMetadataCollection) {
	if factory == nil {
		panic("DefaultEndpointRouteBuilder: request handler factory cannot be nil")
	}
	if des == nil {
		panic("DefaultEndpointRouteBuilder: action descriptor cannot be nil")
	}
	if metadata == nil {
		panic("DefaultEndpointRouteBuilder: endpoint metadata cannot be nil")
	}
	path = normalizeEndpointPath(path)
	t.addEndpoint(path, factory(func(f InvokerFactory) http.IApplicationBuilder {
		return &endpointApplicationBuilder{
			IApplicationBuilder: t._app,
			handler:             t.newEndpointActionHandler(f, des),
		}
	}), method, metadata, des)
}

func (t *DefaultEndpointRouteBuilder) addEndpoint(path string, handler http.RequestHandler, method methods.HttpMethod, metadata *EndpointMetadataCollection, descriptor *ActionDescriptor) {
	if handler == nil {
		panic("DefaultEndpointRouteBuilder: request handler cannot be nil")
	}
	path = normalizeEndpointPath(path)
	endpoint := core.New[*routing.Endpoint](path, handler, metadata)
	if strings.ContainsAny(path, "{}") {
		if err := t.RoutePatterns().Add(method, path, endpoint); err != nil {
			action := "an unknown action"
			if descriptor != nil {
				action = descriptor.FullName()
			}
			panic(fmt.Sprintf("MVC endpoint %s %s (%s): %v", method, path, action, err))
		}
		return
	}
	endpoints := t.DataSources().Endpoints()
	if methodEndpoints, ok := endpoints[method]; ok {
		if existing, found := methodEndpoints[path]; found {
			action := "an unknown action"
			if descriptor != nil {
				action = descriptor.FullName()
			}
			panic(fmt.Sprintf("duplicate MVC endpoint %s %s: %s conflicts with %s", method, path, action, t.endpointActionName(existing)))
		}
	}
	if _, ok := endpoints[method]; !ok {
		endpoints[method] = make(map[string]absrouting.IEndpoint)
	}
	endpoints[method][path] = endpoint
}

func (t *DefaultEndpointRouteBuilder) newEndpointActionHandler(factory InvokerFactory, des *ActionDescriptor) http.RequestHandler {
	if factory == nil {
		return func(context http.IHttpContext) threading.Task {
			context.Response().StatusCode().Set(500)
			return context.Response().CompleteAsync()
		}
	}
	var once sync.Once
	var invoker IActionInvoker
	return func(context http.IHttpContext) threading.Task {
		once.Do(func() {
			invoker = factory(context, des)
		})
		if invoker == nil {
			context.Response().StatusCode().Set(500)
			return context.Response().CompleteAsync()
		}
		return invoker.InvokeAsync(context)
	}
}

func (t *DefaultEndpointRouteBuilder) endpointActionName(endpoint absrouting.IEndpoint) string {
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

func (t *DefaultEndpointRouteBuilder) newEndpointMetadata(des *ActionDescriptor) *EndpointMetadataCollection {
	metadata := core.New[*EndpointMetadataCollection]()
	metadata.Set("__authorization_metadata", core.New[*AuthorizationMetadataFeature](des.AuthorizationType(), des.AuthorizationPolicy()))
	policy := strings.TrimSpace(des.CorsPolicy())
	if des.CorsSkip() {
		metadata.Set("__cors_metadata", core.New[*CorsMetaData]("", true))
	} else if policy != "" {
		metadata.Set("__cors_metadata", core.New[*CorsMetaData](policy, false))
	}
	metadata.Set("__api_explorer_settings", des)
	metadata.Set("__action_descriptor", des)
	return metadata
}
