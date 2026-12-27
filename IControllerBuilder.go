// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

// IControllerBuilder is used to register controllers.
type IControllerBuilder interface {
	// AddController is used to register the controller that
	// implements the IControllerBase interface.
	AddController(IControllerBase)
}
