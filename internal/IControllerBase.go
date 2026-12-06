// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/threading"
)

type IControllerBase interface {
	HttpContext() core.Property[http.IHttpContext]
	Authorize() (authorization.AuthorizeType, string)
	Cors() string
}

type IActionResult interface {
	ExecuteResult(ActionContext)
	ExecuteResultAsync(ActionContext) threading.Task
}

type IControllerBuilder interface {
	Build() collection.List[*ActionDescriptor]
}
