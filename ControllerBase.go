// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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
	_context controllerContextProperty
}

func (t *ControllerBase[T]) Ctor() {}

func (t *ControllerBase[T]) HttpContext() core.Property[http.IHttpContext] {
	return &t._context
}

type controllerContextProperty struct {
	_context http.IHttpContext
}

func (t *controllerContextProperty) Get() http.IHttpContext {
	return t._context
}

func (t *controllerContextProperty) Set(context http.IHttpContext) {
	t._context = context
}

// Authorize the controller with authorization type and
// authorization policy.
//
// Allow override this method to configure authorization options.
func (t *ControllerBase[T]) Authorize() (authorization.AuthorizeType, string) {
	return authorization.Default, ""
}

// Cors selects the Cross-Origin Resource Sharing policy for this controller.
// An empty policy name with skip=false inherits the pipeline policy. Set skip
// to true to disable CORS for the controller.
func (t *ControllerBase[T]) Cors() (string, bool) {
	return "", false
}

// JsonResult serialize any struct instance that meets the
// specifications into JSON format and return an instance of
// IActionResult.
func (t *ControllerBase[T]) JsonResult(value any) IActionResult {
	r := &internal.JsonResult{}
	r.Ctor_(value)
	return r
}
