// Copyright (c) 2025 18lii. All rights reserved.
// Use of this source code is governed by the Apache License 2.0
// that can be found in the LICENSE file.

// Package mvc implements Model-View-Controller support for GO-NETCORE.
//
// Controllers implement IControllerBase. Embed ControllerBase[T] for Web API
// controllers or Controller[T] for page-view controllers. A controller exposes
// its routes through Routing, and AddMvc registers the controller and required
// MVC services with a dependency-injection service collection.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/abs v1.0.2 or a compatible version,
// github.com/go-netcore/core v1.0.2 or a compatible version,
// github.com/go-netcore/ginject v1.0.1 or a compatible version, and
// github.com/go-netcore/routing v1.0.1 or a compatible version are required.
// A Web host such as ghost, banality, or a custom host supplies the HTTP
// pipeline and request contexts.
//
// # Registration and routing
//
// Register controllers before building the service provider:
//
//	type HelloController struct {
//		mvc.ControllerBase[*HelloController]
//	}
//
//	func (c *HelloController) Routing(routes mvc.IControllerRouteBuilder) {
//		routes.AddGet(c.Hello, true)
//	}
//
//	func (*HelloController) Hello() string { return "hello" }
//
//	services := core.New[*ginject.ServiceCollection]()
//	mvc.AddMvc(func(builder mvc.IControllerBuilder) {
//		builder.AddController(&HelloController{})
//	}, true, services)
//
// The boolean passed to AddMvc controls lower-case route generation. The
// configure callback must not be nil. Controllers are keyed by type and built in
// stable type-name order. AddGroup adds a shared prefix, and AddGet, AddPost,
// AddPut, AddPatch, AddDelete, and their WithUrl variants register actions.
// Duplicate HTTP method/path pairs are rejected during route construction.
//
// UseRouting and UseEndpoints install the routing middleware. UseRouting must be
// registered first. UseEndpoints receives an IEndpointRouteBuilder and maps MVC
// controllers either at the default path or with MapControllersRoute(prefix).
//
// # Parameter binding
//
// Structure parameters use json, from, and required tags. GET, DELETE, OPTIONS,
// and HEAD bind from the query string. POST, PUT, and PATCH select JSON,
// URL-encoded form, or multipart form from Content-Type. The from:"query" tag
// forces a field to the query source, and required:"true" validates query, form,
// and JSON fields. The default request-body limit is 28 MiB and is configurable
// through IControllerBuilder.SetMaxRequestBodySize.
//
// Binding failures are classified before reaching application code: malformed
// input returns 400, read timeout returns 408, an oversized body returns 413,
// and client cancellation maps to 499 when a response is still possible.
//
// # Action results
//
// Returning a structure, primitive, or any value serializes it as JSON.
// Returning IActionResult executes a result such as JsonResult or ViewResult.
// Returning error maps nil to an empty 200 response and non-nil to a logged 500
// JSON response. External packages may implement IActionResult and register a
// request-scoped IActionResultExecutor[T] to override built-in execution.
//
// View and ViewWithData resolve views/<controller>/<view>.html below the content
// root and execute it as an html/template. Missing views return 404, invalid or
// escaping paths return 400, and template failures return 500. View execution
// requires an IHttpStaticFileFeature with a configured content root.
//
// # Authorization and CORS
//
// ControllerBase.Authorize defaults to authorization.Default, so actions are
// fail-closed unless explicitly anonymous. Each route registration accepts an
// allowAnonymous override. Cors returns a policy name consumed by the cors and
// security modules; this package does not implement authentication or CORS
// policy evaluation.
//
// # Lifecycle and concurrency
//
// Controllers are preferably resolved from the request scope. Instances created
// by MVC are released after the result task finishes; scope-managed instances
// are not released twice. Route and controller construction happens during
// configuration, while Action execution is request-isolated. An ActionContext,
// HTTP context, result, or request-scoped service must not outlive its request.
//
// Choose exactly one of AddMvc and AddMvcWithView. Configure controllers before
// building the service provider and starting the host.
//
// # Current limitations
//
// The package provides no filters, validation rules, content negotiation, API
// versioning, automatic controller discovery, view cache, hot reload, or
// pluggable template engine. Authentication, authorization algorithms, CORS
// execution, and Swagger/OpenAPI generation belong to other modules or the host.
//
// # Core Objects
//
//	ControllerBase
//	Controller
//	ControllerBuilder
//	ActionDescriptor
//	AddMvc
//	AddMvcWithView
//	UseRouting
//	UseEndpoints
package mvc
