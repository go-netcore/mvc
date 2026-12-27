// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/mvc/internal"
)

// Controller is view controller base class, any controller that
// returns a page view should inherit this class.
//
// See the section 'How to implement a controller for page-view'
// of package document for details.
type Controller[T IControllerBase] struct {
	ControllerBase[T]
	_data any
}

// View can return a page-view; if parameter 'viewName'
// is null, page-view path is '.../views/<ControllerName>/<ActionName>.html', else
// page-view path is '.../views/<ControllerName>/<viewName[0]>.html
func (t *Controller[T]) View(viewName ...string) IActionResult {
	r := &internal.ViewResult{}
	if len(viewName) > 0 {
		r.Ctor4View(viewName[0])
	} else {
		r.Ctor()
	}
	return r
}

// ViewWithData can return a page-view; if parameter 'viewName'
// is null, page-view path is '.../views/<ControllerName>/<ActionName>.html', else
// page-view path is '.../views/<ControllerName>/<viewName[0]>.html
func (t *Controller[T]) ViewWithData(data any, viewName ...string) IActionResult {
	r := &internal.ViewResult{}
	if len(viewName) > 0 {
		r.Ctor4Data(viewName[0], data)
	} else {
		r.Ctor4Data("", data)
	}
	return r
}
