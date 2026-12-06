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

## Requirements

- Go 1.21 or later.
- `github.com/go-netcore/abs v1.0.2` or a compatible version.
- `github.com/go-netcore/core v1.0.2` or a compatible version.
- `github.com/go-netcore/ginject v1.0.1` or a compatible version.
- `github.com/go-netcore/routing v1.0.1` or a compatible version.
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

	_ = services.BuildServiceProvider(nil)
	fmt.Println("mvc services ready")
}
```

Output:

```text
mvc services ready
```

The third argument to `AddMvc` is the service collection. `lower=true` makes
generated Controller/Action paths lowercase. The quick start verifies MVC
registration; a Web host must start the HTTP pipeline to serve requests.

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
	}, app)
})
```

Use `endpoints.MapControllersRoute("/api")` for a shared path prefix.
`UseRouting` must precede `UseEndpoints`, and duplicate HTTP method/path pairs
are rejected during configuration.

## Controllers and Routes

- Web API controllers embed `mvc.ControllerBase[T]`; page controllers embed `mvc.Controller[T]`.
- In `Routing`, use `AddGet`, `AddPost`, `AddPut`, `AddPatch`, and `AddDelete` for the default `{controller}/{action}` route, or the corresponding `WithUrl` methods for custom paths.
- `AddGroup` adds a shared controller prefix. Every route method accepts an optional `allowAnonymous` argument.
- Authorization defaults to fail-closed. Only an explicit `true` or `authorization.AllowAnonymous` controller allows anonymous access by default.
- `Cors` returns a policy name consumed by the `cors` and `security` modules.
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

- GET, DELETE, OPTIONS, and HEAD read parameters from the query string.
- POST, PUT, and PATCH read JSON, URL-encoded forms, or multipart forms according to `Content-Type`.
- `from:"query"` forces a field to read from the query string; a same-named JSON body field cannot override it.
- `required:"true"` applies to query, form, and JSON fields. Missing or invalid input returns 400.
- The default request-body limit is 28 MiB and can be changed with `builder.SetMaxRequestBodySize(size)`.
- Request cancellation, read timeout, and oversized bodies map to 499, 408, and 413; other binding failures return 400.

## Action Results

- Returning a struct, primitive, or `any` serializes the value as JSON.
- Returning `mvc.IActionResult` executes that result, including built-in `JsonResult` and `ViewResult`.
- Returning `error` maps `nil` to an empty 200 response and a non-nil value to a logged 500 JSON response.
- Result writes propagate request cancellation and never append a second error response after the response has started.
- External packages may implement `IActionResult` and register a request-scoped `IActionResultExecutor[T]` to override built-in execution.

`View` and `ViewWithData` resolve `views/<controller>/<view>.html` under the
content root as an `html/template`. Missing views return 404, traversal or
invalid view names return 400, and template failures return 500.

## Lifecycle and Concurrency

Controllers are preferably resolved from the request scope. Controllers created
by MVC are released after the result task completes, while scope-managed
instances are not released twice. Controllers and routes are built during
configuration; Action execution is request-isolated. Do not retain an
`ActionContext`, HTTP context, or request-scoped result after the request ends.

Choose exactly one of `AddMvc` and `AddMvcWithView`. Register controllers before
building the service provider and starting the host.

## Current Limitations

- No filters, validation rules, content negotiation, API versioning, or automatic controller discovery.
- Authentication, authorization algorithms, and CORS execution live in the `security` and `cors` modules.
- Views are parsed on every execution; there is no view cache, hot reload, or pluggable template engine.
- No Swagger/OpenAPI output; use `swago` to generate API documentation.

## Documentation

- [API Reference](https://pkg.go.dev/github.com/go-netcore/mvc)
- [Guides](https://doc.go-netcore.net/en/mvc)
- [Source Repository](https://github.com/go-netcore/mvc)

## License

This project is licensed under the [Apache License 2.0](LICENSE).
