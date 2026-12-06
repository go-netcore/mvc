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
	builder := core.New[*ControllerBuilder](&Options{Lower: true})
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
	provider := services.BuildServiceProvider(nil)
	if provider == nil {
		t.Fatal("AddMvc returned a nil service provider")
	}
	builder := ginject.GetRequiredService[internal.IControllerBuilder](provider)
	descriptors := builder.Build()
	if builder == nil || descriptors.Count() != 2 {
		t.Fatal("AddMvc did not register the configured controller routes")
	}
}

func TestAddMvcWithViewBuildsServiceProvider(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	AddMvcWithView(func(builder IControllerBuilder) {
		builder.AddController(&publicTestController{})
	}, true, services)
	provider := services.BuildServiceProvider(nil)
	if provider == nil {
		t.Fatal("AddMvcWithView returned a nil service provider")
	}
}

func TestAddMvcRejectsMissingConfiguration(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	assertPanic(t, "configuration", func() { AddMvc(nil, true, services) })
	assertPanic(t, "service collection", func() { AddMvc(func(IControllerBuilder) {}, true, nil) })
}

func TestAddControllerRejectsNil(t *testing.T) {
	builder := core.New[*ControllerBuilder](&Options{})
	assertPanic(t, "cannot be nil", func() { builder.AddController(nil) })
}

func TestControllerResultsAreAvailable(t *testing.T) {
	controller := &publicTestController{}
	if controller.View() == nil || controller.JsonResult(struct{}{}) == nil {
		t.Fatal("controller helper methods must return an action result")
	}
}

func TestActionLevelAuthorizationOverridesAnonymousController(t *testing.T) {
	builder := core.New[*ControllerBuilder](&Options{})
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
