// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

// Package mvc implements Model-View-Controller support for GO-NETCORE.
//
// Controllers implement IControllerBase. Embed ControllerBase[T] for Web API
// controllers or Controller[T] for page-view controllers. A controller exposes
// its routes through Routing, and AddMvc registers the controller and required
// MVC services with a dependency-injection service collection.
//
// # View scope
//
// The package supports single-page applications only. View and ViewWithData are
// intended to return a single application entry page; subsequent navigation
// should be handled by the client-side router. Multi-page server-rendered sites,
// layout inheritance, partial views, view components, and view caching are not
// supported, and future releases do not guarantee support for these capabilities.
//
// # Experimental features
//
// AddMvcWithView and the built-in View executor it registers are
// experimental. Their API signatures, view discovery and rendering behavior,
// and dependency contracts may change or be removed without a compatibility
// guarantee. AddMvc remains the stable entry point for controllers and APIs.
// Result types and executor extension contracts are internal to the module;
// the current version does not expose a public API for external packages to
// register or replace result executors. Use AddMvcWithView when view rendering
// is required.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/abs v1.0.9 or a compatible version,
// github.com/go-netcore/core v1.0.8 or a compatible version,
// github.com/go-netcore/ginject v1.0.8 or a compatible version,
// github.com/go-netcore/logging v1.0.6 or a compatible version, and
// github.com/go-netcore/routing v1.0.6 or a compatible version are required.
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
// WithUrl accepts routing-module route patterns after MVC joins and cleans the
// route fragments; repeated '/' separators and standalone '.' or '..' segments
// are collapsed before parsing, so avoid '..' unless traversing out of an
// intended prefix. When lower-case route generation is enabled, static segments
// from AddGroup, controller route names, and WithUrl are lowercased; the
// MapControllersRoute prefix is not lowercased, and parameter and constraint
// expressions keep their original case. MVC rejects duplicate HTTP method/path
// pairs during route construction rather than using the default routing
// builder's last-registration-wins behavior for static paths.
//
// UseRouting and UseEndpoints install the routing middleware. UseRouting must be
// registered first. UseEndpoints receives an IEndpointRouteBuilder and maps MVC
// controllers either at the default path or with MapControllersRoute(prefix).
// ApiExplorerSettings sets the API explorer document group and ignore flag for
// all actions of a controller. When multiple Swagger documents are registered,
// a non-empty group must match the configured document version; when only one
// document is registered, an empty group is included in that document. Setting
// ignore to true excludes all actions of the controller from generated
// documents.
//
// # Parameter binding
//
// Structure parameters use json, from, and required tags. GET, DELETE, OPTIONS,
// and HEAD bind from the query string and matched route parameters. POST, PUT,
// and PATCH select JSON, URL-encoded form, or multipart form from Content-Type
// and can also bind route parameters. The from:"query" tag forces a field to
// the query source, from:"route" forces a field to matched route parameters
// (and may be combined with json:"-"), and required:"true" validates query,
// form, JSON, and route fields. Route lookup prefers an exact parameter name
// and then a unique case-insensitive match. Only exported fields participate in
// binding. Query, form, and route bindings support scalar types, defined scalar
// types, scalar pointers, and types implementing encoding.TextUnmarshaler;
// unsupported types fail during route construction when the source is
// statically query, form, or route. GET, DELETE, OPTIONS, and HEAD reject
// from:"form" and from:"body" during route construction. JSON request bodies
// continue to use encoding/json. MVC does not add a separate request-body size
// limit; the host server is responsible for enforcing it (for example,
// banality's MaxRequestBodySize).
//
// Multipart actions may accept form.IFormFileValues directly or one structure
// parameter containing exported form.IFormFile, []form.IFormFile, or
// collection.ReadonlyCollection[form.IFormFile] fields. File fields use the
// json/form tag name or field name, accept the form/body source, and participate
// in required validation. File fields are available only for POST, PUT, and
// PATCH multipart requests; URL-encoded forms and static query/route sources
// reject them. MVC calls RemoveAll on parsed multipart forms after the Action
// and its result task complete, so file references must not outlive the request.
//
// Binding failures are classified before reaching application code: malformed
// input returns 400, read timeout returns 408, an oversized body returns 413,
// and client cancellation maps to 499 when a response is still possible.
//
// # Action results
//
// Returning a structure, primitive, or any value serializes it as JSON.
// Returning an IActionResult created by ControllerBase.JsonResult,
// Controller.View, or Controller.ViewWithData executes the corresponding
// built-in result.
// Returning error maps nil to an empty 200 response and non-nil to a logged 500
// JSON response. Result types and executor extension contracts are internal to
// the module; the current version does not expose a public API for external
// packages to register or replace result executors.
//
// View and ViewWithData resolve views/<ControllerName>/<ViewName>.html below the
// content root and execute it as an html/template. Lookup tries the original
// case first and falls back to the all-lowercase path when no exact-case file
// exists. Missing views return 404, invalid or escaping paths return 400, and
// template failures return 500. View execution requires an
// IHttpStaticFileFeature with a configured content root and a registered
// internal View executor in the request scope. AddMvcWithView (experimental)
// registers the built-in View executor with TryAdd, while AddMvc does not;
// executing a view result without a registered executor returns 500.
//
// # Authorization and CORS
//
// ControllerBase.Authorize defaults to authorization.Default, so actions are
// fail-closed unless explicitly anonymous. Each route registration accepts an
// allowAnonymous override. Cors returns a policy name and skip flag consumed by
// the cors and security modules. Skip disables CORS, a non-empty name selects a
// named policy, and an empty name inherits the pipeline policy. This package
// does not implement authentication or CORS policy evaluation.
//
// # Lifecycle and concurrency
//
// Controllers are preferably resolved from the request scope. Instances created
// by MVC are released after the result task finishes; scope-managed instances
// are not released twice. Route and controller construction happens during
// configuration, while Action execution is request-isolated. An HTTP context,
// result, or request-scoped service must not outlive its request.
//
// AddMvcWithView (experimental) adds the built-in View executor to AddMvc;
// choose exactly one. Configure controllers before building the service provider
// and starting the host.
//
// MVC endpoint registration must complete during configuration, before the host
// raises ApplicationStarted. Map controllers from the UseEndpoints callback and
// do not register endpoints after startup. In the current implementation, late
// pattern endpoints fail fast through IRoutePatternCollection.Add, while late
// static endpoints write to the temporary Endpoints snapshot and do not affect
// the active route table.
//
// # Current limitations
//
// The package supports single-page applications only and provides no multi-page
// view composition, filters, validation rules, content negotiation, API
// versioning, automatic controller discovery, view cache, hot reload, or
// pluggable template engine, and no public API is provided for external
// packages to register or replace result executors; future releases do not
// guarantee support for these capabilities. Authentication, authorization
// algorithms, CORS execution, and Swagger/OpenAPI generation belong to other
// modules or the host.
//
// # Core Objects
//
//	ControllerBase
//	Controller
//	ControllerBuilder
//	AddMvc
//	AddMvcWithView (experimental)
//	UseRouting
//	UseEndpoints
package mvc
