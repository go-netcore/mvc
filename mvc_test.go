// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"strings"
	"testing"

	"github.com/go-netcore/core"

	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/mvc/internal"
)

func TestControllerBuilderBuildsRoutesDeterministically(t *testing.T) {
	builder := core.New[*ControllerBuilder](true)
	builder.AddController(&publicTestController{})

	first := builder.Build()
	second := builder.Build()
	if first.Count() != 2 || second.Count() != 2 {
		t.Fatalf("descriptor counts = %d and %d, want 2", first.Count(), second.Count())
	}
	wantPaths := []string{"/api/publictest/get", "/api/publictest/update"}
	wantMethods := []methods.HttpMethod{methods.GET, methods.PATCH}
	for index, descriptor := range first.ToArray() {
		path := descriptor.Group() + descriptor.ControllerRouteName() + descriptor.Path()
		if path != wantPaths[index] || descriptor.Method() != wantMethods[index] {
			t.Fatalf("descriptor %d = %s %s, want %s %s", index, descriptor.Method(), path, wantMethods[index], wantPaths[index])
		}
		if second.ToArray()[index].Path() != descriptor.Path() {
			t.Fatal("controller build order must be deterministic")
		}
	}
}

func TestAddMvcRegistersBuilderAndControllers(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	AddMvc(func(builder IControllerBuilder) {
		builder.AddController(&publicTestController{})
	}, true, services)
	provider := services.BuildServiceProvider()
	if provider == nil {
		t.Fatal("AddMvc returned a nil service provider")
	}
	builder := ginject.GetRequiredService[internal.IControllerBuilder](provider)
	descriptors := builder.Build()
	if builder == nil || descriptors.Count() != 2 {
		t.Fatal("AddMvc did not register the configured controller routes")
	}
	if executor, ok := ginject.GetService[internal.IActionResultExecutor[*internal.ViewResult]](provider); ok || executor != nil {
		t.Fatal("AddMvc must not register a ViewResult executor")
	}
}

func TestAddMvcWithViewBuildsServiceProvider(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	AddMvcWithView(func(builder IControllerBuilder) {
		builder.AddController(&publicTestController{})
	}, true, services)
	provider := services.BuildServiceProvider()
	if provider == nil {
		t.Fatal("AddMvcWithView returned a nil service provider")
	}
	executor, ok := ginject.GetService[internal.IActionResultExecutor[*internal.ViewResult]](provider)
	if !ok || executor == nil {
		t.Fatal("AddMvcWithView did not register a ViewResult executor")
	}
	if _, ok := executor.(*internal.ViewResultExecutor); !ok {
		t.Fatalf("ViewResult executor type = %T, want *internal.ViewResultExecutor", executor)
	}
}

func TestAddMvcRejectsMissingConfiguration(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	assertPanic(t, "configuration", func() { AddMvc(nil, true, services) })
	assertPanic(t, "service collection", func() { AddMvc(func(IControllerBuilder) {}, true, nil) })
}

func TestAddControllerRejectsNil(t *testing.T) {
	builder := core.New[*ControllerBuilder](false)
	assertPanic(t, "cannot be nil", func() { builder.AddController(nil) })
}

func TestControllerResultsAreAvailable(t *testing.T) {
	controller := &publicTestController{}
	if controller.View() == nil || controller.JsonResult(struct{}{}) == nil {
		t.Fatal("controller helper methods must return an action result")
	}
}

func TestActionLevelAuthorizationOverridesAnonymousController(t *testing.T) {
	builder := core.New[*ControllerBuilder](false)
	builder.AddController(&anonymousRouteController{})
	descriptors := builder.Build()
	if descriptors.Count() != 1 {
		t.Fatalf("descriptor count = %d, want 1", descriptors.Count())
	}
	if descriptors.ToArray()[0].AuthorizationType() != uint(authorization.Default) {
		t.Fatalf("authorization type = %d, want Default", descriptors.ToArray()[0].AuthorizationType())
	}
}

func TestControllerBaseDefaultsToFailClosedAuthorization(t *testing.T) {
	controller := &publicTestController{}
	typ, policy := controller.Authorize()
	if typ != authorization.Default || policy != "" {
		t.Fatalf("default authorization = (%d, %q), want Default", typ, policy)
	}
	policyName, skip := controller.Cors()
	if policyName != "" || skip {
		t.Fatalf("default CORS = (%q, %v), want inheritance", policyName, skip)
	}
}

func TestControllerBuilderRejectsCorsPolicyWithSkip(t *testing.T) {
	builder := core.New[*ControllerBuilder](false)
	builder.AddController(&conflictingSkipController{})
	assertPanic(t, "cannot be combined", func() { builder.Build() })
}

func TestControllerBuilderRejectsInvalidAuthorization(t *testing.T) {
	tests := []struct {
		name   string
		typ    authorization.AuthorizeType
		policy string
		want   string
	}{
		{name: "unknown type", typ: authorization.AuthorizeType(4), want: "unknown authorization type 4"},
		{name: "empty policy", typ: authorization.Policy, want: "policy name cannot be empty when authorization type is Policy"},
		{name: "whitespace policy", typ: authorization.Policy, policy: " \t", want: "policy name cannot be empty when authorization type is Policy"},
		{name: "empty roles", typ: authorization.Roles, want: "policy name cannot be empty when authorization type is Roles"},
		{name: "whitespace roles", typ: authorization.Roles, policy: "\n", want: "policy name cannot be empty when authorization type is Roles"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			builder := core.New[*ControllerBuilder](false)
			builder.AddController(&authorizationRouteController{typ: test.typ, policy: test.policy})
			assertPanic(t, test.want, func() { builder.Build() })
		})
	}
}

func TestControllerBuilderAcceptsValidAuthorization(t *testing.T) {
	tests := []struct {
		name       string
		typ        authorization.AuthorizeType
		policy     string
		wantType   uint
		wantPolicy string
	}{
		{name: "anonymous", typ: authorization.AllowAnonymous, wantType: uint(authorization.AllowAnonymous)},
		{name: "default", typ: authorization.Default, wantType: uint(authorization.Default)},
		{name: "policy", typ: authorization.Policy, policy: "admin", wantType: uint(authorization.Policy), wantPolicy: "admin"},
		{name: "roles", typ: authorization.Roles, policy: "admin,editor", wantType: uint(authorization.Roles), wantPolicy: "admin,editor"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			builder := core.New[*ControllerBuilder](false)
			builder.AddController(&authorizationRouteController{typ: test.typ, policy: test.policy})
			descriptors := builder.Build()
			if descriptors.Count() != 1 {
				t.Fatalf("descriptor count = %d, want 1", descriptors.Count())
			}
			descriptor := descriptors.ToArray()[0]
			if descriptor.AuthorizationType() != test.wantType || descriptor.AuthorizationPolicy() != test.wantPolicy {
				t.Fatalf("authorization = (%d, %q), want (%d, %q)", descriptor.AuthorizationType(), descriptor.AuthorizationPolicy(), test.wantType, test.wantPolicy)
			}
		})
	}
}

func TestActionAnonymousOverrideSkipsInheritedAuthorizationValidation(t *testing.T) {
	builder := core.New[*ControllerBuilder](false)
	builder.AddController(&authorizationRouteController{
		typ:               authorization.Policy,
		anonymousOverride: true,
	})
	descriptors := builder.Build()
	if descriptors.Count() != 1 {
		t.Fatalf("descriptor count = %d, want 1", descriptors.Count())
	}
	if descriptors.ToArray()[0].AuthorizationType() != uint(authorization.AllowAnonymous) {
		t.Fatalf("authorization type = %d, want AllowAnonymous", descriptors.ToArray()[0].AuthorizationType())
	}
}

type publicTestController struct {
	Controller[*publicTestController]
}

func (t *publicTestController) Routing(builder IControllerRouteBuilder) {
	builder.AddGroup("api/")
	builder.AddGet(t.Get, true)
	builder.AddPatchWithUrl("update/", t.Update, true)
}

func (t *publicTestController) Get() string { return "ok" }
func (t *publicTestController) Update()     {}

type anonymousRouteController struct {
	ControllerBase[*anonymousRouteController]
}

func (t *anonymousRouteController) Authorize() (authorization.AuthorizeType, string) {
	return authorization.AllowAnonymous, ""
}

func (t *anonymousRouteController) Routing(builder IControllerRouteBuilder) {
	builder.AddGet(t.Get, false)
}

func (*anonymousRouteController) Get() {}

type conflictingSkipController struct {
	ControllerBase[*conflictingSkipController]
}

func (t *conflictingSkipController) Cors() (string, bool) {
	return "named", true
}

func (t *conflictingSkipController) Routing(builder IControllerRouteBuilder) {
	builder.AddGet(t.Get, true)
}

func (*conflictingSkipController) Get() {}

type authorizationRouteController struct {
	ControllerBase[*authorizationRouteController]
	typ               authorization.AuthorizeType
	policy            string
	anonymousOverride bool
}

func (t *authorizationRouteController) Authorize() (authorization.AuthorizeType, string) {
	return t.typ, t.policy
}

func (t *authorizationRouteController) Routing(builder IControllerRouteBuilder) {
	if t.anonymousOverride {
		builder.AddGet(t.Get, true)
		return
	}
	builder.AddGet(t.Get)
}

func (*authorizationRouteController) Get() {}

func assertPanic(t *testing.T, contains string, action func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("expected panic containing %q", contains)
		}
		if !strings.Contains(recovered.(string), contains) {
			t.Fatalf("panic = %q, want substring %q", recovered, contains)
		}
	}()
	action()
}
