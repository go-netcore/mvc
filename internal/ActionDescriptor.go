// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"fmt"
	"regexp"
	"strings"
)
import (
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/guid"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/routing/defaults"
)

const (
	fn_reg = `^(.+)\.\((?:[*])?([^)]+)\)\.(\p{L}[\p{L}\p{N}_]*)(?:-fm)?$`
	ct_reg = `^([\p{L}_][\p{L}\p{N}_]*\.)?([\p{L}_][\p{L}\p{N}_]*)(Controller)$`
	arg_er = "The parameters of the controller's method can only use structural elements"
	not_fd = "action descriptor error: not found method in controller"
)

var (
	actionNameRegex     = regexp.MustCompile(fn_reg)
	controllerNameRegex = regexp.MustCompile(ct_reg)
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
	_cors_policy    string
	_cors_skip      bool
	_explorerGroup  string
	_explorerIgnore bool
	_allowAnonymous bool
	_anonymousSet   bool
	_anonymous      bool
	_returnsError   bool
	_lower          bool
	_view           bool
}

func (t *ActionDescriptor) Ctor() {
	t._id = guid.NewGuid().ToMicrosoftString()
	t._routeValues = make(map[string]string)
	t._properties = make(map[any]any)
}

func (t *ActionDescriptor) Ctor_(group, path, name, explorer string, method methods.HttpMethod, controllerType core.Type, allowAnonymous, lower, ignore bool) {
	t.Ctor()
	if controllerType == nil {
		panic("action descriptor error: controller type cannot be nil")
	}
	t._group = group
	t._path = path
	t._method = method
	names := actionNameRegex.FindStringSubmatch(name)
	if len(names) != 4 {
		panic("action descriptor error: invalid action method name '" + name + "'")
	}
	t._name = names[3]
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

// ReturnsError 表示 Action 的返回值按 error 语义处理，而非序列化为 JSON。
func (t *ActionDescriptor) ReturnsError() bool { return t._returnsError }

// SetAllowAnonymousOverride 显式设置单个 Action 的匿名访问策略，覆盖 Controller 默认值。
func (t *ActionDescriptor) SetAllowAnonymousOverride(value bool) {
	t._anonymousSet = true
	t._anonymous = value
}

func (t *ActionDescriptor) AllowAnonymous() bool { return t._allowAnonymous || t._authType == 0 }

func (t *ActionDescriptor) ApiExplorerSettings() (string, bool) {
	return t._explorerGroup, t._explorerIgnore
}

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
	if t._anonymousSet {
		if t._anonymous {
			t._allowAnonymous = true
			t._authType = 0
			t._policy = ""
			return
		}
		t._allowAnonymous = false
		if typ == 0 {
			typ = 1
		}
	}
	t._authType = typ
	t._policy = policy
}
func (t *ActionDescriptor) Cors(policy string, skip bool) {
	t._cors_policy = policy
	t._cors_skip = skip
}

func (t *ActionDescriptor) CorsPolicy() string {
	return t._cors_policy
}

func (t *ActionDescriptor) CorsSkip() bool {
	return t._cors_skip
}

func (t *ActionDescriptor) FullName() string {
	if t == nil {
		return ""
	}
	if t._controllerType == nil {
		return t.Name()
	}
	return t._controllerType.FullName() + "." + t._name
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

// toLower 仅将静态路径段转为小写，保留参数段和正则约束表达式的大小写。
func (t *ActionDescriptor) toLower(s string) string {
	if !t._lower {
		return s
	}
	if !strings.ContainsAny(s, "{}") {
		return strings.ToLower(s)
	}
	segments := strings.Split(s, "/")
	for index, segment := range segments {
		if !strings.ContainsAny(segment, "{}") {
			segments[index] = strings.ToLower(segment)
		}
	}
	return strings.Join(segments, "/")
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
	controllerNames := controllerNameRegex.FindStringSubmatch(controller)
	if len(controllerNames) != 4 {
		panic("action descriptor error: controller type '" + controller + "' must end with 'Controller'")
	}
	t._routeValues[defaults.CONTROLLER] = "/" + controllerNames[2]
	t._displayName = controllerNames[2]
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
			returnType := returns[0].ParameterType()
			if returnType.AssignableTo(core.TypeOf[threading.Task]()) {
				panic("[" + t.ControllerType().FullName() + "." + t._name + "]:\r\n " + "asynchronous Task return values are not supported")
			}
			if returnType.AssignableTo(core.TypeOf[error]()) {
				t._returnsError = true
			}
		}
		parameters := action.GetParameters(true)

		l := len(parameters)
		if l == 0 {
			return
		}
		if l == 1 {
			if parameters[0].ParameterType().IsStruct() || parameters[0].ParameterType().Name() == core.TypeOf[form.IFormFileValues]().Name() {
				if err := validateBindingSources(parameters[0], t._method); err != nil {
					panic("[" + t.ControllerType().FullName() + "." + t._name + "]:\r\n " + err.Error())
				}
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

func validateBindingSources(parameter core.ParameterInfo, method methods.HttpMethod) error {
	queryMethod := isQueryBindingMethod(method)
	bodyMethod := isBodyBindingMethod(method)
	if !queryMethod && !bodyMethod {
		return fmt.Errorf("unsupported HTTP method %q for parameter binding", string(method))
	}
	bindings, err := bindingsFor(parameter)
	if err != nil {
		return err
	}
	for _, binding := range bindings {
		switch binding.source {
		case "", "query", "form", "body", "route":
		default:
			return fmt.Errorf("field %q has unsupported binding source %q", binding.name, binding.source)
		}
		formFile := isFormFileBindingType(binding.fieldType)
		if queryMethod {
			if binding.source == "form" || binding.source == "body" {
				return fmt.Errorf("field %q has unsupported binding source %q for %s", binding.name, binding.source, string(method))
			}
			if formFile || !supportsStringConversion(binding.fieldType) {
				source := binding.source
				if source == "" {
					source = "query"
				}
				return fmt.Errorf("field %q type %q cannot be bound from %s", binding.name, binding.fieldType.String(), source)
			}
			continue
		}
		if formFile {
			if binding.source == "query" || binding.source == "route" {
				return fmt.Errorf("field %q type %q cannot be bound from %s", binding.name, binding.fieldType.String(), binding.source)
			}
			continue
		}
		if binding.source == "query" || binding.source == "form" || binding.source == "route" {
			if !supportsStringConversion(binding.fieldType) {
				return fmt.Errorf("field %q type %q cannot be bound from %s", binding.name, binding.fieldType.String(), binding.source)
			}
		}
	}
	return nil
}

func isQueryBindingMethod(method methods.HttpMethod) bool {
	switch method {
	case methods.GET, methods.HEAD, methods.DELETE, methods.OPTIONS:
		return true
	default:
		return false
	}
}

func isBodyBindingMethod(method methods.HttpMethod) bool {
	switch method {
	case methods.POST, methods.PUT, methods.PATCH:
		return true
	default:
		return false
	}
}
