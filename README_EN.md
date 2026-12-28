# GO-NETCORE MVC

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/mvc.svg)](https://pkg.go.dev/github.com/go-netcore/mvc)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/mvc.svg?style=flat-square)](https://github.com/go-netcore/mvc/tags)

<div align="left">

[中文](README.md) | English

</div>

`mvc` provides Controller/Action support, explicit route registration, parameter
binding, JSON and View results, and endpoint integration for GO-NETCORE.
Controllers implement `IControllerBase`; embed `ControllerBase[T]` for Web APIs
and `Controller[T]` for page views.

The module relies on `routing` for endpoint matching and `http` for request
contexts and responses. It does not listen on TCP, parse HTTP, implement
authentication, or discover view templates.

**View scope: the `mvc` module supports single-page applications (SPAs) only.**
`View` and `ViewWithData` are intended to return a single application entry page;
subsequent navigation should be handled by the client-side router. The module
does not provide server-side page composition, layout inheritance, partials,
view components, or view caching for multi-page sites.
Future releases do not guarantee support for these multi-page application capabilities.

**Experimental: `AddMvcWithView` and the built-in View executor it registers.**
Their API signatures, view discovery and rendering behavior, and related dependency contracts
may change or be removed without a compatibility guarantee. `AddMvc` remains the stable entry
point for controllers and Web APIs. Result types and executor extension contracts are internal
to the module; the current version does not expose a public API for external packages to register
or replace result executors. Use `AddMvcWithView` when view rendering is required.

## Requirements

- Go 1.21 or later.
- `github.com/go-netcore/abs v1.0.9` or a compatible version.
- `github.com/go-netcore/core v1.0.8` or a compatible version.
- `github.com/go-netcore/ginject v1.0.8` or a compatible version.
- `github.com/go-netcore/logging v1.0.6` or a compatible version.
- `github.com/go-netcore/routing v1.0.6` or a compatible version.
- A runtime host such as `ghost`, `banality`, `http`, or a custom implementation.

## Installation

```bash
go get github.com/go-netcore/mvc@latest
```

## Quick Start

The program below defines an anonymous `HelloController`, registers it with MVC
services, and builds the dependency-injection container:

```go
package main

import (
	"fmt"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/mvc"
)

type HelloController struct {
	mvc.ControllerBase[*HelloController]
}

func (c *HelloController) Routing(routes mvc.IControllerRouteBuilder) {
	routes.AddGet(c.Hello, true)
}

func (*HelloController) Hello() string {
	return "hello"
}

func main() {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvc(func(builder mvc.IControllerBuilder) {
		builder.AddController(&HelloController{})
	}, true, services)

	_ = services.BuildServiceProvider()
	fmt.Println("mvc services ready")
}
```

Output:

```text
mvc services ready
```

The third argument to `AddMvc` is the service collection. `lower=true`
lowercases static segments from `AddGroup`, controller route names, and
`WithUrl` without changing the `MapControllersRoute` prefix. The quick start
verifies MVC registration; a Web host must start the HTTP pipeline to serve
requests.

## Host Integration

With `ghost`, register MVC in service configuration, then call `UseRouting`
before `UseEndpoints` in the HTTP pipeline:

```go
builder.ConfigureServices(func(_ ghost.IWebHostBuilderContext, services ginject.IServiceCollection) {
	mvc.AddMvc(func(builder mvc.IControllerBuilder) {
		builder.AddController(&HelloController{})
	}, true, services)
})

builder.Configure(func(app http.IApplicationBuilder, _ ghost.IWebHostBuilderContext) {
	mvc.UseRouting(app)
	mvc.UseEndpoints(func(endpoints mvc.IEndpointRouteBuilder) {
		endpoints.MapControllers()
	}, false, app)
})
```

`enablelog` controls only successful endpoint INFORMATION logs; failure and
cancellation logs are always emitted. Production hosts normally pass `false`.

Use `endpoints.MapControllersRoute("/api")` for a shared path prefix.
`UseRouting` must precede `UseEndpoints`; MVC rejects every duplicate HTTP
method/path pair during configuration rather than using the routing default
builder's last-registration-wins behavior for static paths.

## Controllers and Routes

- Web API controllers embed `mvc.ControllerBase[T]`; page controllers embed `mvc.Controller[T]`.
- In `Routing`, use `AddGet`, `AddPost`, `AddPut`, `AddPatch`, and `AddDelete` for the default `{controller}/{action}` route, or the corresponding `WithUrl` methods for custom paths.
- `WithUrl` accepts routing-module patterns such as `{id}`, `{id?}`, `{id=1}`, `{*path}`, and the `int`, `guid`, `minlength(n)`, `maxlength(n)`, and `regex(expr)` constraints.
- `AddGroup` adds a shared controller prefix. Every route method accepts an optional `allowAnonymous` argument.
- Authorization defaults to fail-closed. Only an explicit `true` or `authorization.AllowAnonymous` controller allows anonymous access by default.
- `Cors` returns `(policyName string, skip bool)`: `skip=true` disables CORS for the controller; otherwise a non-empty name selects a named policy and an empty name inherits the pipeline CORS policy.
- `lower=true` lowercases static segments only in `AddGroup`, controller route names, and `WithUrl`; the `MapControllersRoute` prefix is not lowercased, and parameter segments and constraint expressions keep their original case.
- MVC cleans the joined path before template parsing, collapsing repeated `/` separators and standalone `.` or `..` segments; use `..` carefully because it can traverse out of an earlier joined segment and change the final path.
- `ApiExplorerSettings(group, ignore)` configures the Swagger document group and ignore flag for every action of the controller: `ignore=true` excludes the controller; with multiple documents, `group` must match the `SwaggerDoc.Version`; with a single document, an empty group is included; without a call, the group is empty.
- Action descriptors and route registration use deterministic ordering for diagnostics and API generation.

## Parameter Binding

Structure parameters bind through `json`, `from`, and `required` tags:

```go
type UserQuery struct {
	ID   int64  `json:"id" from:"query" required:"true"`
	Name string `json:"name" required:"true"`
}

func (*HelloController) Find(query *UserQuery) any {
	return query
}
```

Route-pattern parameters bind through `from:"route"`:

```go
func (c *HelloController) Routing(routes mvc.IControllerRouteBuilder) {
	routes.AddGetWithUrl("/orders/{id:int}", c.GetOrder, true)
}

type OrderParams struct {
	ID   int64  `json:"-" from:"route" required:"true"`
	Name string `json:"name" from:"query"`
}

func (*HelloController) GetOrder(params *OrderParams) any {
	return params
}
```

- GET, DELETE, OPTIONS, and HEAD read fields from the query string and matched route parameters.
- POST, PUT, and PATCH read JSON, URL-encoded forms, or multipart forms according to `Content-Type`, and can also bind matched route parameters.
- Multipart actions may accept `form.IFormFileValues` directly or a single structure parameter. Exported `form.IFormFile`, `[]form.IFormFile`, and `collection.ReadonlyCollection[form.IFormFile]` fields read the upload matching their `json`/`form` tag name or field name. File fields use `from:"form"` (or an omitted source) and cannot be bound by `application/x-www-form-urlencoded`.
- `from:"query"` forces a field to read from the query string; a same-named JSON body field cannot override it.
- `from:"route"` forces a field to read only from matched route parameters; it can be combined with `json:"-"` so a JSON body cannot override the route value. Route-value lookup prefers an exact name and then a unique case-insensitive match.
- `required:"true"` applies to query, form, JSON, route, and file fields. Missing or invalid input returns 400.
- Only exported fields participate in binding; unexported fields are ignored.
- `from` accepts `query`, `form`, `body`, and `route`. GET, DELETE, OPTIONS, and HEAD reject `form` and `body` during route construction.
- Non-file query, form, and route bindings support built-in scalars, defined scalar types, scalar pointers, and types implementing `encoding.TextUnmarshaler`. Unsupported field types fail during configuration when the source is statically query, form, or route. File fields are bound only by POST, PUT, and PATCH multipart requests; GET, HEAD, DELETE, OPTIONS, and `from:"query"`/`from:"route"` file fields fail during configuration. Default JSON bodies still use `encoding/json`, so complex types remain supported.
- MVC does not add a separate request-body size limit; configure it on the host server (for example, banality `MaxRequestBodySize`).
- Request cancellation, read timeout, and oversized bodies map to 499, 408, and 413; other binding failures return 400.

## Action Results

- Returning a struct, primitive, or `any` serializes the value as JSON.
- Returning an `mvc.IActionResult` created by `ControllerBase.JsonResult`, `Controller.View`, or
  `Controller.ViewWithData` executes the corresponding built-in result.
- Returning `error` maps `nil` to an empty 200 response and a non-nil value to a logged 500 JSON response.
- Result writes propagate request cancellation and never append a second error response after the response has started.
- Result types and executor extension contracts are internal to the module; the current version
  does not expose a public API for external packages to register or replace result executors.

`View` and `ViewWithData` resolve `views/<ControllerName>/<ViewName>.html` under
the content root as an `html/template`, trying the original case first and
falling back to the all-lowercase path when no exact-case file exists. Missing
views return 404, traversal or invalid view names return 400, and template
failures return 500. View execution requires a registered
internal View executor in the request scope. `AddMvcWithView` (experimental)
registers the built-in View executor with `TryAdd`, while `AddMvc` does not register one;
executing a view result without a registered executor returns 500
(`view executor is not registered`).

## Lifecycle and Concurrency

Controllers are preferably resolved from the request scope. Controllers created
by MVC are released after the result task completes, while scope-managed
instances are not released twice. Controllers and routes are built during
configuration; Action execution is request-isolated. Do not retain an
HTTP context or request-scoped result after the request ends.

After the Action and its result task complete, MVC calls `RemoveAll` on the parsed
multipart form to close file handles and release temporary files. An Action may
read `IFormFile` while it is running, but must not retain the reference after the
request ends. Application code may also call `RemoveAll` earlier; the operation
is idempotent.

`AddMvcWithView` (experimental) adds the built-in View executor to `AddMvc`; choose exactly one.
Register controllers before building the service provider and starting the host.

MVC endpoint registration must complete during configuration, before the host
raises `ApplicationStarted`. A normal host calls `MapControllers` or
`MapControllersRoute` from the `UseEndpoints` callback in `Startup.Configure`;
registering endpoints after startup is unsupported. In the current
implementation, late pattern endpoints panic because
`IRoutePatternCollection.Add` returns an error, while late static endpoints do
not fail fast: they write to the temporary snapshot returned by `Endpoints()`,
never enter the active route table, and must not be relied upon.

## Current Limitations

- Single-page applications only; no multi-page sites, layout inheritance, partials, view components, or view caching, and future releases do not guarantee support.
- No filters, validation rules, content negotiation, API versioning, or automatic controller discovery.
- Authentication, authorization algorithms, and CORS execution live in the `security` and `cors` modules.
- Views are parsed on every execution; there is no view cache, hot reload, or pluggable template engine.
- No public API is provided for external packages to register or replace result executors.
- `AddMvcWithView` and its built-in View executor are experimental; their API, view discovery, and rendering contracts may change incompatibly.
- No Swagger/OpenAPI output; use `swago` to generate API documentation.

## Documentation

- [API Reference](https://pkg.go.dev/github.com/go-netcore/mvc)
- [Guides](https://doc.go-netcore.net/en/mvc)
- [Source Repository](https://github.com/go-netcore/mvc)

## License

This project is licensed under the [Apache License 2.0](LICENSE).
