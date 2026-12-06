// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import "github.com/go-netcore/routing"

type IEndpointRouteBuilder interface {
	routing.IEndpointRouteBuilder
	// MapControllers map all registered controller routes.
	MapControllers()
	// MapControllersRoute map all registered controllers,
	// with parameter 'prefix' as the routing prefix.
	MapControllersRoute(prefix string)
}
