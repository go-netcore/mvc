// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/mvc/internal"
	"github.com/go-netcore/routing"
)

// AddMvc register MVC related services to the DI container to support
// the controller API and registering controllers for MVC services.
//
// Parameter 'lower' represents whether to lowercase MVC routing.
func AddMvc(configure func(builder IControllerBuilder), lower bool, services ginject.IServiceCollection) ginject.IServiceCollection {
	if services == nil {
		panic("AddMvc: service collection cannot be nil")
	}
	if configure == nil {
		panic("AddMvc: controller configuration cannot be nil")
	}
	builder := core.New[*ControllerBuilder](&Options{Lower: lower})
	configure(builder)
	parameterPolicy := core.New[*internal.ParameterPolicy]()
	parameterPolicy.SetMaxRequestBodySize(builder.maxRequestBodySize())
	// Register required service
	services.AddTransient(core.TypeOf[*internal.DefaultTypeActivatorCache](), core.TypeOf[*internal.DefaultTypeActivatorCache]())
	ginject.AddSingletonByFactory(func(provider core.IServiceProvider) internal.IControllerBuilder {
		return builder
	}, services)

	services.AddSingleton(core.TypeOf[internal.IControllerActivator](), core.TypeOf[*internal.DefaultControllerActivator]())
	services.AddTransient(core.TypeOf[internal.IControllerActionEndpointFactory](), core.TypeOf[*internal.ControllerActionEndpointFactory]())
	services.AddSingleton(core.TypeOf[internal.IActionInvokerFactory](), core.TypeOf[*internal.ActionInvokerFactory]())
	ginject.AddSingletonByFactory(func(core.IServiceProvider) *internal.ParameterPolicy {
		return parameterPolicy
	}, services)
	ginject.AddSingletonByFactory(func(core.IServiceProvider) internal.IResultExecutorProvider {
		return &resultExecutorProvider{}
	}, services)
	//__add_mvc_core(configure, services)
	// Register routing service
	routing.AddRouting(services)
	return services
}

// AddMvcWithView register MVC related services to the DI container
// to support the design pattern of Model-View-Controller and registering
// controllers for MVC services.
//
// Parameter 'lower' represents whether to lowercase MVC routing.
func AddMvcWithView(configure func(builder IControllerBuilder), lower bool, services ginject.IServiceCollection) ginject.IServiceCollection {
	AddMvc(configure, lower, services)
	return services
}

// UseRouting register the necessary routing middleware for MVC
// services to the HTTP pipeline.
func UseRouting(app http.IApplicationBuilder) http.IApplicationBuilder {
	return routing.UseRouting[*internal.DefaultEndpointRouteBuilder](app)
}

// UseEndpoints register the necessary endpoint middleware for
// MVC services to the HTTP pipeline.
func UseEndpoints(configure func(endpoints IEndpointRouteBuilder), app http.IApplicationBuilder) {
	routing.UseEndpoints(configure, app)
}

type ActionDescriptor = internal.ActionDescriptor
