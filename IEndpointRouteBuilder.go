// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

import "github.com/go-netcore/routing"

type IEndpointRouteBuilder interface {
	routing.IEndpointRouteBuilder
	// MapControllers map all registered controller routes.
	MapControllers() routing.IEndpointFilterBuilder
	// MapControllersRoute map all registered controllers,
	// with parameter 'prefix' as the routing prefix.
	MapControllersRoute(prefix string) routing.IEndpointFilterBuilder
}
