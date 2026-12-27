// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

// IController provides the behavior of page-view controller.
type IController interface {
	IControllerBase
	// View represents return a page-view.
	//
	// When parameter is empty, search for files with the same
	// name as the caller's name, otherwise, search for view
	// files with the same name as viewName[0].
	View(viewName ...string) IActionResult
	ViewWithData(data any, viewName ...string) IActionResult
}
