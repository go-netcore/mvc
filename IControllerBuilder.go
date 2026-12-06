// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

// IControllerBuilder is used to register controllers.
type IControllerBuilder interface {
	// AddController is used to register the controller that
	// implements the IControllerBase interface.
	AddController(IControllerBase)
	// SetMaxRequestBodySize configures the maximum size of a structured
	// request body accepted by MVC parameter binding.
	SetMaxRequestBodySize(int64)
}
