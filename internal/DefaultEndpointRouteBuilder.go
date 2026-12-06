// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "strings"
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/routing"
)

type DefaultEndpointRouteBuilder struct {
	*routing.EndpointRouteBuilder
	_app		http.IApplicationBuilder
	_typ		core.Type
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
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	factory := ginject.GetRequiredService[IControllerActionEndpointFactory](t.ServiceProvider())
	builder := ginject.GetRequiredService[IControllerBuilder](t.ServiceProvider())
	factory.Create(route, t._map, builder.Build())
}

func (t *DefaultEndpointRouteBuilder) _map(path string, factory RequestHandlerFactory, des *ActionDescriptor, method methods.HttpMethod) {
	sources := t.DataSources().(*routing.EndpointDataSource)
	metadata := core.New[*EndpointMetadataCollection]()
	metadata.Set(path, des.AuthorizationType())
	metadata.Set(path, des.AuthorizationPolicy())
	metadata.Set("__cors_metadata", core.New[*CorsMetaData](des.CorsPolicy()))
	metadata.Set("__api_explorer_settings", des)
	sources.AddRequestHandler(path, factory(func(f InvokerFactory) http.IApplicationBuilder {
		app := t.CreateApplicationBuilder()
		if f == nil {
			return nil
		}
		app.Run(func(context http.IHttpContext) threading.Task {
			return f(context, des).InvokeAsync(context)
		})
		return app
	}), method, metadata)
}
