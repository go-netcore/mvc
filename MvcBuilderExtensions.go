// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/mvc/internal"
	"github.com/go-netcore/routing"
)

// AddMvc registers MVC-related services in the DI container to support
// controller APIs and controller registration. It registers the built-in
// JSON result executor but does not register a View result executor.
//
// Parameter 'lower' represents whether to lowercase MVC routing.
func AddMvc(configure func(builder IControllerBuilder), lower bool, services ginject.IServiceCollection) ginject.IServiceCollection {
	if services == nil {
		panic("AddMvc: service collection cannot be nil")
	}
	if configure == nil {
		panic("AddMvc: controller configuration cannot be nil")
	}
	builder := core.New[*ControllerBuilder](lower)
	configure(builder)
	parameterPolicy := core.New[*internal.ParameterPolicy]()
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
	services.TryAdd(core.TypeOf[internal.IActionResultExecutor[*internal.JsonResult]](), core.TypeOf[*internal.JsonResultExecutor](), ginject.Singleton)
	routing.AddRouting(services)
	return services
}

// Experimental: AddMvcWithView registers MVC-related services together with
// the built-in internal View result executor. Existing internal registrations
// for the View executor are preserved. The function, the built-in View
// executor, and their view discovery and rendering contracts may change or be
// removed without a compatibility guarantee.
//
// Parameter 'lower' represents whether to lowercase MVC routing.
func AddMvcWithView(configure func(builder IControllerBuilder), lower bool, services ginject.IServiceCollection) ginject.IServiceCollection {
	services = AddMvc(configure, lower, services)
	services.TryAdd(core.TypeOf[internal.IActionResultExecutor[*internal.ViewResult]](), core.TypeOf[*internal.ViewResultExecutor](), ginject.Singleton)
	return services
}

// UseRouting register the necessary routing middleware for MVC
// services to the HTTP pipeline.
func UseRouting(app http.IApplicationBuilder) http.IApplicationBuilder {
	return routing.UseRouting[*internal.DefaultEndpointRouteBuilder](app)
}

// UseEndpoints register the necessary endpoint middleware for
// MVC services to the HTTP pipeline. When enablelog is true, successful
// endpoint execution emits an INFORMATION log; failure and cancellation logs
// are always emitted.
func UseEndpoints(configure func(endpoints IEndpointRouteBuilder), enablelog bool, app http.IApplicationBuilder) {
	routing.UseEndpoints(configure, enablelog, app)
}

// ActionDescriptor is not exported from the root package in the current
// internal descriptor implementation.
// type ActionDescriptor = internal.ActionDescriptor
