// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

// IControllerRouteBuilder configures routes for current controller.
type IControllerRouteBuilder interface {
	// AddGroup add the current Controller route to the specified prefix
	// group, with parameter 'name' as the group name
	AddGroup(name string)
	// AddGet configure the specified method as HTTP GET, route as the
	// {controller}/{action}, and parameter 'allowAnonymous' to determine
	// whether anonymous access is allowed.
	AddGet(action any, allowAnonymous ...bool)
	// AddGetWithUrl configure the specified method as HTTP GET, route as
	// the {controller}/{url}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddGetWithUrl(url string, action any, allowAnonymous ...bool)
	// AddPost configure the specified method as HTTP POST, route as the
	// {controller}/{action}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddPost(action any, allowAnonymous ...bool)
	// AddPostWithUrl configure the specified method as HTTP POST, route
	// as the {controller}/{url}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddPostWithUrl(url string, action any, allowAnonymous ...bool)
	// AddPut configure the specified method as HTTP PUT, route as the
	// {controller}/{action}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddPut(action any, allowAnonymous ...bool)
	// AddPutWithUrl configure the specified method as HTTP PUT, route as the
	// {controller}/{url}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddPutWithUrl(url string, action any, allowAnonymous ...bool)
	// AddPatch configure the specified method as HTTP PATCH, route as the
	// {controller}/{action}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddPatch(action any, allowAnonymous ...bool)
	// AddPatchWithUrl configure the specified method as HTTP PATCH and use the
	// custom route, route as the {controller}/{url}, and parameter
	// allowAnonymous to determine whether anonymous access is allowed.
	AddPatchWithUrl(url string, action any, allowAnonymous ...bool)
	// AddDelete configure the specified method as HTTP DELETE, route as the
	// {controller}/{action}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddDelete(action any, allowAnonymous ...bool)
	// AddDeleteWithUrl configure the specified method as HTTP DELETE, route
	// as the {controller}/{url}, and parameter allowAnonymous to determine
	// whether anonymous access is allowed.
	AddDeleteWithUrl(url string, action any, allowAnonymous ...bool)

	// ApiExplorerSettings sets the API explorer document group and ignore flag
	// for every action of the current controller. When multiple Swagger
	// documents are registered, a non-empty group must match the configured
	// document version; when only one document is registered, an empty group is
	// included in that document. Setting ignore to true excludes all actions of
	// the controller from generated documents.
	ApiExplorerSettings(group string, ignore bool)
}
