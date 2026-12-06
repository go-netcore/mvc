// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
)
import (
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
)

type context struct {
	obj            any
	path           string
	method         methods.HttpMethod
	allowAnonymous bool
	anonymousSet   bool
	caller         string
}

type RouteBuilder struct {
	_group          string
	_controllerType core.Type
	_descriptions   []*ActionDescriptor
	_routes         []context
	_apiGroup       string
	_ignore         bool
	_lower          bool
}

func (t *RouteBuilder) Ctor(controllerType core.Type, lower bool) {
	if controllerType == nil {
		panic("route builder error: controller type cannot be nil")
	}
	t._controllerType = controllerType
	t._lower = lower
	t._descriptions = make([]*ActionDescriptor, 0)
	t._routes = make([]context, 0)
}

func (t *RouteBuilder) ActionDescriptions() []*ActionDescriptor {
	return t._descriptions
}

func (t *RouteBuilder) AddGroup(name string) {
	t._group = t.fixPath(name)
}

func (t *RouteBuilder) AddGet(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, "", methods.GET, "AddGet", allowAnonymous))
}

func (t *RouteBuilder) AddGetWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, t.fixPath(url), methods.GET, "AddGetWithUrl", allowAnonymous))
}

func (t *RouteBuilder) AddPost(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, "", methods.POST, "AddPost", allowAnonymous))
}

func (t *RouteBuilder) AddPostWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, t.fixPath(url), methods.POST, "AddPostWithUrl", allowAnonymous))
}

func (t *RouteBuilder) AddPut(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, "", methods.PUT, "AddPut", allowAnonymous))
}

func (t *RouteBuilder) AddPutWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, t.fixPath(url), methods.PUT, "AddPutWithUrl", allowAnonymous))
}

func (t *RouteBuilder) AddPatch(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, "", methods.PATCH, "AddPatch", allowAnonymous))
}

func (t *RouteBuilder) AddPatchWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, t.fixPath(url), methods.PATCH, "AddPatchWithUrl", allowAnonymous))
}

func (t *RouteBuilder) AddDelete(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, "", methods.DELETE, "AddDelete", allowAnonymous))
}

func (t *RouteBuilder) AddDeleteWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, newRouteContext(action, t.fixPath(url), methods.DELETE, "AddDeleteWithUrl", allowAnonymous))
}

func newRouteContext(action any, path string, method methods.HttpMethod, caller string, allowAnonymous []bool) context {
	route := context{obj: action, path: path, method: method, caller: caller}
	if len(allowAnonymous) > 0 {
		route.anonymousSet = true
		route.allowAnonymous = allowAnonymous[0]
	}
	return route
}
func (t *RouteBuilder) ApiExplorerSettings(group string, ignore bool) {
	t._apiGroup = group
	t._ignore = ignore
}

const (
	__seg_1 = "the object must be a function to be added as a route"
	__seg_2 = "%s.Routing.%s(%s) \r\n- the object must belong to %s in order to be added as a route"
)

var __reg = actionNameRegex

func (t *RouteBuilder) Build() {
	for _, route := range t._routes {
		if route.obj == nil {
			panic(fmt.Sprintf("%s.Routing.%s(nil) \r\n- %s", t._controllerType.FullName(), route.caller, __seg_1))
		}
		typ := core.GetType(route.obj)
		name := functionName(route.obj)
		ctn := t._controllerType.FullName()
		switch {
		case !typ.IsFunc():
			panic(fmt.Sprintf("%s.Routing.%s(%s) \r\n- %s", ctn, route.caller, name, __seg_1))
		case len(__reg.FindStringSubmatch(name)) != 4:
			panic(fmt.Sprintf("%s.Routing.%s(%s) \r\n- %s", ctn, route.caller, name, "the object is invalid"))
		case t.check(name):
			panic(fmt.Sprintf("%s.Routing.%s(%s) \r\n- %s", ctn, route.caller, name, "the object is invalid"))
		default:
			names := __reg.FindStringSubmatch(name)
			parent := strings.Join([]string{names[1], names[2]}, "/")
			if parent != ctn {
				panic(fmt.Sprintf(__seg_2, ctn, route.caller, name, ctn))
			}
		}
		descriptor := core.New[*ActionDescriptor](t._group, route.path, name, t._apiGroup, route.method, t._controllerType, route.allowAnonymous, t._lower, t._ignore)
		if route.anonymousSet {
			descriptor.SetAllowAnonymousOverride(route.allowAnonymous)
		}
		t._descriptions = append(t._descriptions, descriptor)
	}
}

func functionName(value any) string {
	if value == nil {
		return ""
	}
	ref := reflect.ValueOf(value)
	if ref.Kind() != reflect.Func || ref.IsNil() {
		return ""
	}
	function := runtime.FuncForPC(ref.Pointer())
	if function == nil {
		return ""
	}
	return function.Name()
}

func (t *RouteBuilder) fixPath(path string) string {
	if path == "" {
		return ""
	}
	return normalizeEndpointPath(path)
}

func (t *RouteBuilder) check(name string) bool {
	switch {
	case strings.Contains(name, "HttpContext"):
		return true
	case strings.Contains(name, "Authorize"):
		return true
	case strings.Contains(name, "Cors"):
		return true
	case strings.Contains(name, "Routing"):
		return true
	}
	return false
}

var _check = map[string]bool{
	"HttpContext": false,
	"Authorize":   false,
	"Cors":        false,
	"Routing":     false,
}
