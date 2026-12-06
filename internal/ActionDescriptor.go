// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"regexp"
	"strings"
)
import (
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/guid"
	"github.com/go-netcore/routing/defaults"
)

const (
	fn_reg = "^([a-zA-Z0-9]+.*)\\.\\((.*)\\)\\.([a-zA-Z0-9]+)"
	ct_reg = "^([a-zA-Z0-9]+\\.)?([a-zA-Z0-9]+)(Controller$)"
	arg_er = "The parameters of the controller's method can only use structural elements"
	not_fd = "action descriptor error: not found method in controller"
)

type ActionDescriptor struct {
	core.Object[*ActionDescriptor]
	_id             string
	_name           string
	_displayName    string
	_routeValues    map[string]string
	_parameter      core.ParameterInfo
	_return         core.ParameterInfo
	_properties     map[any]any
	_group          string
	_path           string
	_method         methods.HttpMethod
	_controllerType core.Type
	_authType       uint
	_policy         string
	_cors			string
	_explorerGroup	string
	_explorerIgnore	bool
	_allowAnonymous bool
	_lower          bool
	_view			bool
}

func (t *ActionDescriptor) Ctor() {
	t._id = guid.NewGuid().ToMicrosoftString()
	t._routeValues = make(map[string]string)
	t._properties = make(map[any]any)
}

func (t *ActionDescriptor) Ctor_(group, path, name, explorer string, method methods.HttpMethod, controllerType core.Type, allowAnonymous, lower, ignore bool) {
	t.Ctor()
	t._group = group
	t._path = path
	t._method = method
	names := regexp.MustCompile(fn_reg).FindStringSubmatch(name)
	t._name = names[len(names)-1]
	t._controllerType = controllerType
	t._allowAnonymous = allowAnonymous
	t._lower = lower
	t.createRouteValue(t._group, t._controllerType.Name(), t._path)
	t.verifyParameter()
	t._explorerGroup = explorer
	t._explorerIgnore = ignore
}

func (t *ActionDescriptor) Id() string { return t._id }

func (t *ActionDescriptor) Name() string { return t._name }

func (t *ActionDescriptor) DisplayName() string { return t._displayName }

func (t *ActionDescriptor) Path() string { return t.toLower(t._routeValues[defaults.PATH]) }

func (t *ActionDescriptor) ControllerRouteName() string {
	return t.toLower(t._routeValues[defaults.CONTROLLER])
}

func (t *ActionDescriptor) ControllerType() core.Type { return t._controllerType }

func (t *ActionDescriptor) Group() string { return t.toLower(t._routeValues[defaults.GROUP]) }

func (t *ActionDescriptor) Method() methods.HttpMethod { return t._method }

func (t *ActionDescriptor) Parameter() core.ParameterInfo { return t._parameter }

func (t *ActionDescriptor) Returner() core.ParameterInfo { return t._return }

func (t *ActionDescriptor) AllowAnonymous() bool { return t._allowAnonymous || t._authType == 0 }

func (t *ActionDescriptor) ApiExplorerSettings() (string, bool) { return t._explorerGroup, t._explorerIgnore }

func (t *ActionDescriptor) View() core.Property[bool] {
	return core.PropertyFactory(func() bool {
		return t._view
	}, func(b bool) {
		t._view = b
	})
}

func (t *ActionDescriptor) AuthorizationType() uint {
	if t._allowAnonymous {
		return 0
	}
	return t._authType
}

func (t *ActionDescriptor) AuthorizationPolicy() string {
	if t._allowAnonymous {
		return ""
	}
	return t._policy
}

func (t *ActionDescriptor) Authorization(typ uint, policy string) {
	t._authType = typ
	t._policy = policy
}
func (t *ActionDescriptor) Cors(policy string) {
	t._cors = policy
}

func (t *ActionDescriptor) CorsPolicy() string {
	return t._cors
}
//func (t *ActionDescriptor) BoundProperties() core.Property[[]ParameterDescriptor] {
//	return core.PropertyFactory(func() []ParameterDescriptor {
//		return t._boundProperties
//	}, func(m []ParameterDescriptor) { t._boundProperties = m })
//}
//
//func (t *ActionDescriptor) FilterDescriptors() core.Property[[]FilterDescriptor] {
//	return core.PropertyFactory(func() []FilterDescriptor {
//		return t._filterDescriptors
//	}, func(m []FilterDescriptor) { t._filterDescriptors = m })
//}

func (t *ActionDescriptor) Properties() core.Property[map[any]any] {
	return core.PropertyFactory(func() map[any]any {
		return t._properties
	}, func(m map[any]any) { t._properties = m })
}

func (t *ActionDescriptor) toLower(s string) string {
	if t._lower {
		return strings.ToLower(s)
	}
	return s
}

func (t *ActionDescriptor) createRouteValue(group, controller, path string) {
	if group != "" {
		if !strings.HasPrefix(group, "/") {
			t._routeValues[defaults.GROUP] = "/" + group
		} else {
			t._routeValues[defaults.GROUP] = group
		}
	} else {
		t._routeValues[defaults.GROUP] = group
	}
	ct_names := regexp.MustCompile(ct_reg).FindStringSubmatch(controller)
	t._routeValues[defaults.CONTROLLER] = "/" + ct_names[len(ct_names)-2]
	t._displayName = ct_names[len(ct_names)-2]
	if path == "" {
		t._routeValues[defaults.PATH] = "/" + t._name
	} else {
		if !strings.HasPrefix(path, "/") {
			t._routeValues[defaults.PATH] = "/" + path
		} else {
			t._routeValues[defaults.PATH] = path
		}
	}
}

func (t *ActionDescriptor) verifyParameter() {
	if action, ok := t._controllerType.GetMethod(t._name); ok {
		returns := action.GetParameters(false)
		if len(returns) > 1 {
			panic("[" + t.ControllerType().FullName() + "." + t._name + "]:\r\n " + "the action can only have a maximum of 1 return parameter")
		}
		if len(returns) > 0 {
			t._return = returns[0]
		}
		parameters := action.GetParameters(true)

		l := len(parameters)
		if l == 0 {
			return
		}
		if l == 1 {
			if parameters[0].ParameterType().IsStruct() || parameters[0].ParameterType().Name() == core.TypeOf[form.IFormFileValues]().Name() {
				t._parameter = parameters[0]
			} else {
				panic("[" + t.ControllerType().FullName() + "." + t._name + "]:\r\n " + arg_er)
			}
		} else {
			panic("[" + t.ControllerType().FullName() + "." + t._name + "]:\r\n " + "the action can only have one structural parameter")
		}
	} else {
		panic("[" + t._controllerType.FullName() + "." + t._name + "]:\r\n " + not_fd)
	}
}
