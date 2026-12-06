// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/core"
)

// IControllerBase is base interface of controller,
// all controllers must implement this interface.
type IControllerBase interface {
	// HttpContext represents the context of current http request
	HttpContext() core.Property[http.IHttpContext]
	// Routing configure the controller's method as routing.
	Routing(builder IControllerRouteBuilder)
	// Authorize the controller with authorization types
	// and authorization policies.
	//
	// The AuthorizeType are divided into authorization.AllowAnonymous,
	// authorization.Default, authorization.Policy and authorization.Roles;
	// When AuthorizeType is 2 or 3, the return value of string cannot be
	// empty.
	Authorize() (authorization.AuthorizeType, string)
	// Cors represents policy name of Cross-Origin sharing resource.
	Cors() string
}
