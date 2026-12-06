// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/core"
	"github.com/go-netcore/mvc/internal"
)

// ControllerBase is API controller base class, any API controller
// should inherit this class.
//
// See the section 'How to implement a controller for Web API' of
// package document for details.
type ControllerBase[T IControllerBase] struct {
	_context		http.IHttpContext
}

func (t *ControllerBase[T]) Ctor() {}

func (t *ControllerBase[T]) HttpContext() core.Property[http.IHttpContext] {
	return core.PropertyFactory(func() http.IHttpContext {
		return t._context
	}, func(context http.IHttpContext) {
		t._context = context
	})
}
// Authorize the controller with authorization type and
// authorization policy.
//
// Allow override this method to configure authorization options.
func (t *ControllerBase[T]) Authorize() (authorization.AuthorizeType, string) {
	return authorization.AllowAnonymous, ""
}
// Cors represents policy name of Cross-Origin sharing resource.
//
// Allow override this method to configure authorization options.
func (t *ControllerBase[T]) Cors() string {
	return ""
}
// JsonResult serialize any struct instance that meets the
// specifications into JSON format and return an instance of
// IActionResult.
func (t *ControllerBase[T]) JsonResult(value any) IActionResult {
	r := &internal.JsonResult{}
	r.Ctor_(value)
	return r
}
