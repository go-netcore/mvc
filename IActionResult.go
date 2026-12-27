// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/mvc/internal"
)

// IActionResult abstracts the behavior standards of objects
// returned by controller methods to ensure that objects can
// be processed correctly.
type IActionResult interface {
	// ExecuteResult is called by the MVC internal mechanism
	// at runtime.
	ExecuteResult(internal.ActionContext)
	// ExecuteResultAsync is asynchronous version of
	// ExecuteResult, called by the MVC internal mechanism
	// at runtime.
	ExecuteResultAsync(internal.ActionContext) threading.Task
}
