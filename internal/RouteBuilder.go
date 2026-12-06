// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"fmt"
	"regexp"
	"strings"
)
import (
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
)

type context struct {
	obj					any
	path				string
	method				methods.HttpMethod
	allowAnonymous		bool
	caller				string
}

type RouteBuilder struct {
	_group          string
	_controllerType core.Type
	_descriptions   []*ActionDescriptor
	_routes			[]context
	_apiGroup		string
	_ignore			bool
	_lower          bool
}

func (t *RouteBuilder) Ctor(controllerType core.Type, lower bool) {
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
	t._routes = append(t._routes, context{ action, "", methods.GET, len(allowAnonymous) > 0 && allowAnonymous[0], "AddGet"})
}

func (t *RouteBuilder) AddGetWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, context{ action, t.fixPath(url), methods.GET, len(allowAnonymous) > 0 && allowAnonymous[0], "AddGetWithUrl" })
}

func (t *RouteBuilder) AddPost(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, context{ action, "", methods.POST, len(allowAnonymous) > 0 && allowAnonymous[0], "AddPost" })
}

func (t *RouteBuilder) AddPostWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, context{ action, t.fixPath(url), methods.POST, len(allowAnonymous) > 0 && allowAnonymous[0], "AddPostWithUrl" })
}

func (t *RouteBuilder) AddPut(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, context{ action, "", methods.PUT, len(allowAnonymous) > 0 && allowAnonymous[0], "AddPut" })
}

func (t *RouteBuilder) AddPutWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, context{ action, t.fixPath(url), methods.PUT, len(allowAnonymous) > 0 && allowAnonymous[0], "AddPutWithUrl" })
}

func (t *RouteBuilder) AddDelete(action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, context{ action, "", methods.DELETE, len(allowAnonymous) > 0 && allowAnonymous[0], "AddDelete" })
}

func (t *RouteBuilder) AddDeleteWithUrl(url string, action any, allowAnonymous ...bool) {
	t._routes = append(t._routes, context{ action, t.fixPath(url), methods.DELETE, len(allowAnonymous) > 0 && allowAnonymous[0], "AddDeleteWithUrl" })
}
func (t *RouteBuilder) ApiExplorerSettings(group string, ignore bool) {
	t._apiGroup = group
	t._ignore = ignore
}
const (
	__seg_1 = "the object must be a function to be added as a route"
	__seg_2 = "%s.Routing.%s(%s) \r\n- the object must belong to %s in order to be added as a route"
)
var __reg *regexp.Regexp = regexp.MustCompile("(.*)\\.\\(\\*(.*)\\)\\.(.*)-fm")

func (t *RouteBuilder) Build() {
	for _, route := range t._routes {
		typ := core.GetType(route.obj)
		ctn := t._controllerType.FullName()
		switch {
		case !typ.IsFunc():
			panic(fmt.Sprintf("%s.Routing.%s(%s) \r\n- %s", ctn, route.caller, typ.Name(), __seg_1))
		case !__reg.MatchString(typ.Name()):
			panic(fmt.Sprintf("%s.Routing.%s(%s) \r\n- %s", ctn, route.caller, typ.Name(), "the object is invalid"))
		case t.check(typ.Name()):
			panic(fmt.Sprintf("%s.Routing.%s(%s) \r\n- %s", ctn, route.caller, typ.Name(), "the object is invalid"))
		case __reg.MatchString(typ.Name()):
			names := __reg.FindStringSubmatch(typ.Name())
			parent := strings.Join([]string{ names[1], names[2]}, "/")
			if parent != ctn {
				panic(fmt.Sprintf(__seg_2, ctn, route.caller, typ.Name(), ctn))
			}
		}
		t._descriptions = append(t._descriptions, core.New[*ActionDescriptor](t._group, route.path, typ.Name(), t._apiGroup, route.method, t._controllerType, route.allowAnonymous, t._lower, t._ignore))
	}
}

func (t *RouteBuilder) fixPath(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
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

var _check = map[string]bool {
	"HttpContext":	false,
	"Authorize":	false,
	"Cors":			false,
	"Routing":		false,
}