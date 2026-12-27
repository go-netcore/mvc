// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	absrouting "github.com/go-netcore/abs/routing"
	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/logging"
	"github.com/go-netcore/routing"
)

func TestJoinRoutePath(t *testing.T) {
	tests := []struct {
		name  string
		parts []string
		want  string
	}{
		{name: "empty", want: "/"},
		{name: "root", parts: []string{"/"}, want: "/"},
		{name: "default route", parts: []string{"", "/route", "/Get"}, want: "/route/Get"},
		{name: "prefix and slashes", parts: []string{"api/", "/v1//", "route/", "/get/"}, want: "/api/v1/route/get"},
		{name: "clean traversal", parts: []string{"api", "..", "users"}, want: "/users"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := joinRoutePath(test.parts...); got != test.want {
				t.Fatalf("joinRoutePath(%q) = %q, want %q", test.parts, got, test.want)
			}
		})
	}
}

func TestNormalizeEndpointPath(t *testing.T) {
	tests := map[string]string{
		"":           "/",
		"api":        "/api",
		"/api/":      "/api",
		"/api///":    "/api",
		" /api/ ":    "/api",
		"/":          "/",
		"/api/users": "/api/users",
	}
	for input, want := range tests {
		if got := normalizeEndpointPath(input); got != want {
			t.Errorf("normalizeEndpointPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRouteBuilderAllowsKeywordSubstringsInActionNames(t *testing.T) {
	controller := &keywordActionController{}
	builder := core.New[*RouteBuilder](core.TypeOf[*keywordActionController](), false)
	builder.AddGet(controller.Login)
	builder.AddGet(controller.GetCorsPolicy)
	builder.AddGet(controller.RoutingInfo)
	builder.AddGet(controller.AuthorizeUser)
	builder.AddGet(controller.ReadHttpContext)
	builder.Build()

	descriptions := builder.ActionDescriptions()
	want := []string{"Login", "GetCorsPolicy", "RoutingInfo", "AuthorizeUser", "ReadHttpContext"}
	if len(descriptions) != len(want) {
		t.Fatalf("descriptor count = %d, want %d", len(descriptions), len(want))
	}
	for index, descriptor := range descriptions {
		if descriptor.Name() != want[index] {
			t.Fatalf("descriptor %d name = %q, want %q", index, descriptor.Name(), want[index])
		}
	}
}

func TestRouteBuilderAllowsKeywordSubstringsInControllerTypeName(t *testing.T) {
	controller := &CorsKeywordController{}
	builder := core.New[*RouteBuilder](core.TypeOf[*CorsKeywordController](), false)
	builder.AddGet(controller.Login)
	builder.Build()
	if descriptions := builder.ActionDescriptions(); len(descriptions) != 1 || descriptions[0].Name() != "Login" {
		t.Fatalf("descriptors = %#v, want Login action", descriptions)
	}
}

func TestRouteBuilderRejectsReservedActionMethodNames(t *testing.T) {
	controller := &reservedActionController{}
	tests := []struct {
		name   string
		action any
	}{
		{name: "HttpContext", action: controller.HttpContext},
		{name: "Authorize", action: controller.Authorize},
		{name: "Cors", action: controller.Cors},
		{name: "Routing", action: controller.Routing},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			builder := core.New[*RouteBuilder](core.TypeOf[*reservedActionController](), false)
			builder.AddGet(test.action)
			assertPanicContains(t, "the object is invalid", func() { builder.Build() })
		})
	}
}

func TestControllerActionEndpointFactoryRoutes(t *testing.T) {
	controller := &routeController{}
	tests := []struct {
		name   string
		route  string
		group  string
		path   string
		method methods.HttpMethod
		action any
		want   string
	}{
		{name: "default", method: methods.GET, action: controller.Get, want: "/route/Get"},
		{name: "prefix and group", route: "api/", group: "/v1/", method: methods.POST, action: controller.Other, want: "/api/v1/route/Other"},
		{name: "root action path", route: "", group: "", path: "/", method: methods.GET, action: controller.Get, want: "/route"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			descriptor := testDescriptor(test.group, test.path, test.method, test.action)
			var paths []string
			factory := &ControllerActionEndpointFactory{}
			factory.Create(test.route, func(path string, _ RequestHandlerFactory, _ *ActionDescriptor, _ methods.HttpMethod) {
				paths = append(paths, path)
			}, collection.List[*ActionDescriptor]{descriptor})
			if len(paths) != 1 || paths[0] != test.want {
				t.Fatalf("mapped paths = %#v, want [%q]", paths, test.want)
			}
		})
	}
}

func TestControllerActionEndpointFactoryViewRoutes(t *testing.T) {
	controller := &routeController{}
	descriptor := testDescriptor("/v1/", "/detail/", methods.GET, controller.Get)
	descriptor.View().Set(true)
	var paths []string
	factory := &ControllerActionEndpointFactory{}
	factory.Create("ignored", func(path string, _ RequestHandlerFactory, _ *ActionDescriptor, _ methods.HttpMethod) {
		paths = append(paths, path)
	}, collection.List[*ActionDescriptor]{descriptor})
	want := []string{"/v1/route/detail.html", "/v1/route/detail"}
	if len(paths) != len(want) || paths[0] != want[0] || paths[1] != want[1] {
		t.Fatalf("view paths = %#v, want %#v", paths, want)
	}
}

func TestEndpointApplicationBuilderBuildReturnsHandler(t *testing.T) {
	called := false
	handler := func(http.IHttpContext) threading.Task {
		called = true
		return threading.CompletedTask()
	}
	builder := &endpointApplicationBuilder{handler: handler}
	built := builder.Build()
	if built == nil {
		t.Fatal("Build() returned nil handler")
	}
	built(newTestContext(methods.GET, "/adapter")).Wait()
	if !called {
		t.Fatal("adapter Build() handler was not invoked")
	}
}

func TestDefaultEndpointRouteBuilderMapsHandlersWithoutApplicationBuild(t *testing.T) {
	sources, routingProvider := newTestEndpointDataSource()
	app := &recordingApplicationBuilder{provider: newTestEndpointProvider(sources, routingProvider)}
	routeBuilder := core.New[*DefaultEndpointRouteBuilder](app)
	newCalls := app.newCalls

	var invoked []string
	handlerFactory := func(factory AppFactory) http.RequestHandler {
		built := factory(func(_ http.IHttpContext, descriptor *ActionDescriptor) IActionInvoker {
			return &testActionInvoker{invoke: func(http.IHttpContext) threading.Task {
				invoked = append(invoked, descriptor.Name())
				return threading.CompletedTask()
			}}
		})
		if built == nil {
			t.Fatal("endpoint application builder is nil")
		}
		return built.Build()
	}

	first := descriptorForAction(core.TypeOf[*zeroParameterController](), methods.GET, (&zeroParameterController{}).Get)
	second := descriptorForAction(core.TypeOf[*zeroParameterController](), methods.POST, (&zeroParameterController{}).Post)
	routeBuilder._map("/probe/get", handlerFactory, first, methods.GET)
	routeBuilder._map("/probe/post", handlerFactory, second, methods.POST)

	if app.newCalls != newCalls {
		t.Fatalf("application builder New() calls = %d, want %d", app.newCalls, newCalls)
	}
	if app.buildCalls != 0 {
		t.Fatalf("application builder Build() calls = %d, want 0", app.buildCalls)
	}

	getEndpoint, _, ok := sources.TryGetEndpoint(methods.GET, "/probe/get")
	if !ok {
		t.Fatal("GET endpoint was not registered")
	}
	postEndpoint, _, ok := sources.TryGetEndpoint(methods.POST, "/probe/post")
	if !ok {
		t.Fatal("POST endpoint was not registered")
	}
	getEndpoint.RequestHandler()(newTestContext(methods.GET, "/probe/get")).Wait()
	postEndpoint.RequestHandler()(newTestContext(methods.POST, "/probe/post")).Wait()
	if len(invoked) != 2 || invoked[0] != first.Name() || invoked[1] != second.Name() {
		t.Fatalf("invoked actions = %#v, want [%q %q]", invoked, first.Name(), second.Name())
	}
}

func TestDefaultEndpointRouteBuilderHandlerReturns500WithoutInvoker(t *testing.T) {
	sources, routingProvider := newTestEndpointDataSource()
	app := &recordingApplicationBuilder{provider: newTestEndpointProvider(sources, routingProvider)}
	routeBuilder := core.New[*DefaultEndpointRouteBuilder](app)
	handlerFactory := func(factory AppFactory) http.RequestHandler {
		built := factory(func(http.IHttpContext, *ActionDescriptor) IActionInvoker { return nil })
		return built.Build()
	}
	descriptor := descriptorForAction(core.TypeOf[*zeroParameterController](), methods.GET, (&zeroParameterController{}).Get)
	routeBuilder._map("/probe/missing-invoker", handlerFactory, descriptor, methods.GET)

	endpoint, _, ok := sources.TryGetEndpoint(methods.GET, "/probe/missing-invoker")
	if !ok {
		t.Fatal("endpoint was not registered")
	}
	ctx := newTestContext(methods.GET, "/probe/missing-invoker")
	endpoint.RequestHandler()(ctx).Wait()
	if ctx.response.status != 500 || !ctx.response.started {
		t.Fatalf("missing invoker response = %d started=%v, want 500 started", ctx.response.status, ctx.response.started)
	}
}

func TestDefaultEndpointRouteBuilderCachesInvokerPerEndpoint(t *testing.T) {
	var factoryCalls atomic.Int32
	var invokes atomic.Int32
	routeBuilder := core.New[*DefaultEndpointRouteBuilder]()
	handler := routeBuilder.newEndpointActionHandler(func(http.IHttpContext, *ActionDescriptor) IActionInvoker {
		factoryCalls.Add(1)
		return &testActionInvoker{invoke: func(http.IHttpContext) threading.Task {
			invokes.Add(1)
			return threading.CompletedTask()
		}}
	}, nil)

	workers := 16
	var wait sync.WaitGroup
	wait.Add(workers)
	for index := 0; index < workers; index++ {
		go func() {
			defer wait.Done()
			handler(newTestContext(methods.GET, "/probe/cached")).Wait()
		}()
	}
	wait.Wait()
	if got := factoryCalls.Load(); got != 1 {
		t.Fatalf("invoker factory calls = %d, want 1", got)
	}
	if got := invokes.Load(); got != int32(workers) {
		t.Fatalf("action invocations = %d, want %d", got, workers)
	}
}

func TestNewEndpointMetadataUsesExplicitAuthorizationMetadata(t *testing.T) {
	routeBuilder := core.New[*DefaultEndpointRouteBuilder]()
	controller := &routeController{}
	descriptor := testDescriptor("", "", methods.GET, controller.Get)
	descriptor.Authorization(2, "policy")
	metadata := routeBuilder.newEndpointMetadata(descriptor)
	values := metadata.Get("__authorization_metadata")
	if len(values) != 1 {
		t.Fatalf("authorization metadata length = %d, want 1", len(values))
	}
	value, ok := values[0].(*AuthorizationMetadataFeature)
	if !ok || value == nil {
		t.Fatalf("authorization metadata value = %#v", values[0])
	}
	if value.AuthorizeType() != uint(2) || value.Policy() != "policy" {
		t.Fatalf("authorization metadata = (%d, %q)", value.AuthorizeType(), value.Policy())
	}
	if metadata.Get("/api/users/") != nil {
		t.Fatal("authorization metadata must not be stored under an endpoint path")
	}
	if metadata.Get("__cors_metadata") != nil {
		t.Fatal("inherited CORS policy must not write endpoint metadata")
	}
	if metadata.Get("__api_explorer_settings") == nil {
		t.Fatal("API explorer metadata must be present")
	}
}

func TestNewEndpointMetadataWritesNamedCorsPolicy(t *testing.T) {
	routeBuilder := core.New[*DefaultEndpointRouteBuilder]()
	controller := &routeController{}
	descriptor := testDescriptor("", "", methods.GET, controller.Get)
	descriptor.Cors(" named ", false)

	values := routeBuilder.newEndpointMetadata(descriptor).Get("__cors_metadata")
	if len(values) != 1 {
		t.Fatalf("CORS metadata length = %d, want 1", len(values))
	}
	metadata, ok := values[0].(*CorsMetaData)
	if !ok {
		t.Fatalf("CORS metadata type = %T", values[0])
	}
	if metadata.PolicyName() != "named" || metadata.Skip() {
		t.Fatalf("CORS metadata = (%q, %v), want (named, false)", metadata.PolicyName(), metadata.Skip())
	}
}

func TestNewEndpointMetadataWritesExplicitCorsSkip(t *testing.T) {
	routeBuilder := core.New[*DefaultEndpointRouteBuilder]()
	controller := &routeController{}
	descriptor := testDescriptor("", "", methods.GET, controller.Get)
	descriptor.Cors("named", true)

	values := routeBuilder.newEndpointMetadata(descriptor).Get("__cors_metadata")
	if len(values) != 1 {
		t.Fatalf("CORS metadata length = %d, want 1", len(values))
	}
	metadata, ok := values[0].(*CorsMetaData)
	if !ok {
		t.Fatalf("CORS metadata type = %T", values[0])
	}
	if metadata.PolicyName() != "" || !metadata.Skip() {
		t.Fatalf("CORS metadata = (%q, %v), want (empty, true)", metadata.PolicyName(), metadata.Skip())
	}
}

func TestEndpointMetadataCollectionPreservesOrderAndReturnsSnapshots(t *testing.T) {
	metadata := core.New[*EndpointMetadataCollection]()
	metadata.Set("policy", "first")
	metadata.Set("policy", "second")

	got := metadata.Get("policy")
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("metadata = %#v", got)
	}
	got[0] = "changed"
	fresh := metadata.Get("policy")
	if fresh[0] != "first" {
		t.Fatal("mutating the returned metadata slice changed internal state")
	}
}

func TestEndpointMetadataCollectionZeroValueSupportsSet(t *testing.T) {
	var metadata EndpointMetadataCollection
	metadata.Set("policy", "first")
	got := metadata.Get("policy")
	if len(got) != 1 || got[0] != "first" {
		t.Fatalf("metadata = %#v", got)
	}
}

func TestEndpointMetadataCollectionConcurrentAccess(t *testing.T) {
	metadata := core.New[*EndpointMetadataCollection]()
	const workers = 16
	const iterations = 80
	var wait sync.WaitGroup
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer wait.Done()
			for i := 0; i < iterations; i++ {
				metadata.Set("values", worker*iterations+i)
				values := metadata.Get("values")
				if len(values) > 0 {
					values[0] = -1
				}
			}
		}(worker)
	}
	wait.Wait()
	if got := len(metadata.Get("values")); got != workers*iterations {
		t.Fatalf("metadata count = %d, want %d", got, workers*iterations)
	}
}

func TestActionInvokerFactoryCacheSeparatesActionsAtSamePath(t *testing.T) {
	controller := &routeController{}
	getDescriptor := testDescriptor("", "", methods.GET, controller.Get)
	otherDescriptor := testDescriptor("", "", methods.POST, controller.Other)
	policy := core.New[*ParameterPolicy]()
	factory := &ActionInvokerFactory{}
	factory.Ctor_(nil, policy, nil)
	ctx := newTestContext(methods.GET, "/same-path")
	logger := core.New[*logging.Logger[ActionInvoker]]()
	t.Cleanup(func() {
		if err := logger.CloseWithTimeout(time.Second); err != nil {
			t.Errorf("close action invoker test logger: %v", err)
		}
	})
	ctx.services = &fixedServiceProvider{services: map[uint32]any{
		core.TypeOf[*logging.Logger[ActionInvoker]]().Guid(): logger,
	}}

	first := factory.CreateInvoker(ctx, getDescriptor)
	other := factory.CreateInvoker(ctx, otherDescriptor)
	repeated := factory.CreateInvoker(ctx, getDescriptor)
	if first == nil || other == nil || repeated == nil {
		t.Fatal("expected invokers to be created")
	}
	if first == other {
		t.Fatal("different actions at the same request path must not share an invoker")
	}
	if first != repeated {
		t.Fatal("the same action should reuse its cached invoker")
	}
}

func TestParameterPolicyBindsQueryValues(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "Query")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.GET, "/query")
	ctx.request.query = url.Values{
		"name":   {"alice"},
		"age":    {"31"},
		"score":  {"1.25"},
		"active": {"true"},
		"id":     {"9"},
	}
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*queryBinding)
	if binding.Name != "alice" || binding.Age != 31 || binding.Score != 1.25 || !binding.Active || binding.ID != 9 {
		t.Fatalf("unexpected query binding: %#v", binding)
	}

	ctx.request.query["age"] = []string{"not-an-int"}
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), `field "age"`) {
		t.Fatalf("conversion error = %v, want field context", err)
	}
	ctx.request.query["age"] = []string{"31"}
	ctx.request.query.Del("name")
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("required error = %v, want required field error", err)
	}
}

func TestParameterPolicyBindsJSONAndValidatesRequiredFields(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "JSONBody")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/json")
	ctx.request.contentType = []string{"Application/JSON; charset=UTF-8"}
	ctx.request.body = &testBodyReader{data: []byte(`{"name":"alice","age":31,"score":1.25,"active":true,"id":99}`)}
	ctx.request.query = url.Values{"id": {"7"}}

	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*jsonBinding)
	if binding.Name != "alice" || binding.Age != 31 || binding.ID != 7 {
		t.Fatalf("unexpected JSON binding: %#v", binding)
	}

	ctx.request.body = &testBodyReader{data: []byte(`{"id":99}`)}
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("missing JSON required field error = %v", err)
	}
	ctx.request.body = &testBodyReader{data: []byte(`{"name":null,"id":99}`)}
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("null JSON required field error = %v", err)
	}
	ctx.request.body = &testBodyReader{data: []byte(`{"name":"alice"}`)}
	ctx.request.query.Del("id")
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "id") {
		t.Fatalf("missing query sourced required field error = %v", err)
	}
}

func TestParameterPolicyPOSTDoesNotBindQueryByDefault(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "JSONBody")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/json")
	ctx.request.contentType = []string{APPLICATION_JSON}
	ctx.request.body = &testBodyReader{data: []byte(`{"id":99}`)}
	ctx.request.query = url.Values{"name": {"from-query"}, "id": {"7"}}
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("POST must not satisfy body fields from the query string: %v", err)
	}
}

func TestParameterPolicyBindsFormAndIgnoresQueryOnlyValues(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "Form")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/form")
	ctx.request.contentType = []string{APPLICATION_X_WWW_FORM_UNLENCODED}
	ctx.request.hasForm = true
	ctx.request.query = url.Values{"name": {"query"}}
	ctx.request.formValues = &form.Values{Forms: url.Values{"name": {"body", "query"}}}
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	if value.(*formBinding).Name != "body" {
		t.Fatalf("form value = %q, want body", value.(*formBinding).Name)
	}

	ctx.request.formValues = &form.Values{Forms: url.Values{"name": {"query"}}}
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("query-only form value error = %v", err)
	}
}

func TestParameterPolicyRejectsFormParseErrors(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "Form")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/form")
	ctx.request.contentType = []string{APPLICATION_X_WWW_FORM_UNLENCODED}
	ctx.request.hasForm = true
	values := &form.Values{}
	if err := values.Parse(); err == nil {
		t.Fatal("expected form parsing to fail without a request feature")
	}
	ctx.request.formValues = values

	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "parse form") {
		t.Fatalf("form parse error = %v, want parse context", err)
	}
}

func TestParameterPolicySupportsPatchJSON(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "JSONBody")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.PATCH, "/json")
	ctx.request.contentType = []string{APPLICATION_JSON}
	ctx.request.body = &testBodyReader{data: []byte(`{"name":"alice","id":99}`)}
	ctx.request.query = url.Values{"id": {"7"}}
	if _, err := policy.Create(ctx, parameter); err != nil {
		t.Fatalf("PATCH JSON binding failed: %v", err)
	}
}

func TestParameterPolicyBindsValueStructParameters(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "ValueQuery")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.GET, "/value")
	ctx.request.query = url.Values{"name": {"value"}, "id": {"12"}}
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(valueBinding)
	if binding.Name != "value" || binding.ID != 12 {
		t.Fatalf("unexpected value binding: %#v", binding)
	}
}

func TestViewResultExecutorStatusAndTraversalProtection(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "views", "route"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "views", "route", "get.html"), []byte("hello {{.}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.html"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	controller := &routeController{}
	descriptor := testDescriptor("", "", methods.GET, controller.Get)
	executor := core.New[*ViewResultExecutor]()

	success := core.New[*ViewResult]("", "world")
	ctx := viewContext(t, root)
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, success).Wait()
	if ctx.response.status != 200 || ctx.response.body != "hello world" {
		t.Fatalf("successful view response = %d %q", ctx.response.status, ctx.response.body)
	}

	missing := core.New[*ViewResult]("missing")
	ctx = viewContext(t, root)
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, missing).Wait()
	if ctx.response.status != 404 {
		t.Fatalf("missing view status = %d, want 404", ctx.response.status)
	}

	traversal := core.New[*ViewResult]("../../secret")
	ctx = viewContext(t, root)
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, traversal).Wait()
	if ctx.response.status != 400 || strings.Contains(ctx.response.body, "secret") {
		t.Fatalf("traversal response = %d %q, want 400 without file content", ctx.response.status, ctx.response.body)
	}

	ctx = newTestContext(methods.GET, "/route/get")
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, success).Wait()
	if ctx.response.status != 500 {
		t.Fatalf("missing static feature status = %d, want 500", ctx.response.status)
	}
}

func TestViewResultExecutorPreservesExistingResponseStatus(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "views", "route"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "views", "route", "get.html"), []byte("hello {{.}}"), 0o644); err != nil {
		t.Fatal(err)
	}

	controller := &routeController{}
	descriptor := testDescriptor("", "", methods.GET, controller.Get)
	executor := core.New[*ViewResultExecutor]()
	ctx := viewContext(t, root)
	ctx.response.status = 202
	result := core.New[*ViewResult]("", "world")
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, result).Wait()
	if ctx.response.status != 202 || ctx.response.body != "hello world" {
		t.Fatalf("response = %d %q, want 202 hello world", ctx.response.status, ctx.response.body)
	}
}

func TestViewResultExecutorPreservesViewPathCase(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "views", "Home"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "views", "Home", "Index.html"), []byte("mixed case"), 0o644); err != nil {
		t.Fatal(err)
	}

	controller := &HomeController{}
	descriptor := core.New[*ActionDescriptor]("", "", functionName(controller.Index), "", methods.GET, core.TypeOf[*HomeController](), false, false, false)
	executor := core.New[*ViewResultExecutor]()

	ctx := viewContext(t, root)
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, core.New[*ViewResult]()).Wait()
	if ctx.response.status != 200 || ctx.response.body != "mixed case" {
		t.Fatalf("exact-case view response = %d %q, want 200 %q", ctx.response.status, ctx.response.body, "mixed case")
	}

	if err := os.RemoveAll(filepath.Join(root, "views", "Home")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "views", "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "views", "home", "index.html"), []byte("lower case"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx = viewContext(t, root)
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, core.New[*ViewResult]()).Wait()
	if ctx.response.status != 200 || ctx.response.body != "lower case" {
		t.Fatalf("lowercase fallback response = %d %q, want 200 %q", ctx.response.status, ctx.response.body, "lower case")
	}
}

func TestViewResultExecutorSkipsBodyWhenResponseStarted(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "views", "route"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "views", "route", "get.html"), []byte("hello {{.}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	descriptor := testDescriptor("", "", methods.GET, (&routeController{}).Get)
	executor := core.New[*ViewResultExecutor]()
	ctx := viewContext(t, root)
	ctx.response.started = true
	ctx.response.status = 202
	ctx.response.body = "partial"
	ctx.response.contentType = "text/plain"

	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, core.New[*ViewResult]("", "world")).Wait()
	if ctx.response.status != 202 || ctx.response.body != "partial" || ctx.response.contentType != "text/plain" {
		t.Fatalf("started view response was modified: status=%d body=%q content-type=%q", ctx.response.status, ctx.response.body, ctx.response.contentType)
	}
	if ctx.response.writeCalls != 0 || ctx.response.completeCalls != 1 {
		t.Fatalf("started view writes/completes = %d/%d, want 0/1", ctx.response.writeCalls, ctx.response.completeCalls)
	}
}

type stubViewResultExecutor struct {
	task threading.Task
}

func (t stubViewResultExecutor) ExecuteAsync(ActionContext, *ViewResult) threading.Task {
	return t.task
}

func TestViewResultRequiresRegisteredExecutor(t *testing.T) {
	tests := []struct {
		name       string
		executor   IActionResultExecutor[*ViewResult]
		wantStatus int
		wantBody   string
	}{
		{
			name:       "missing executor",
			wantStatus: 500,
			wantBody:   "view executor is not registered",
		},
		{
			name:       "nil executor task",
			executor:   stubViewResultExecutor{},
			wantStatus: 500,
			wantBody:   "view executor returned a nil task",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := newTestContext(methods.GET, "/route/get")
			if test.executor != nil {
				ctx.services = &fixedServiceProvider{services: map[uint32]any{
					core.TypeOf[IActionResultExecutor[*ViewResult]]().Guid(): test.executor,
				}}
			}
			result := core.New[*ViewResult]()
			actionContext := ActionContext{_httpContext: ctx}
			result.ExecuteResultAsync(actionContext).Wait()
			if ctx.response.status != test.wantStatus || ctx.response.body != test.wantBody {
				t.Fatalf("response = %d %q, want %d %q", ctx.response.status, ctx.response.body, test.wantStatus, test.wantBody)
			}
		})
	}
}

func TestJsonResultExecutorReturnsValidErrorJSON(t *testing.T) {
	ctx := newTestContext(methods.GET, "/json")
	result := core.New[*JsonResult](make(chan int))
	executor := core.New[*JsonResultExecutor]()
	executor.ExecuteAsync(ActionContext{_httpContext: ctx}, result).Wait()
	if ctx.response.status != 500 {
		t.Fatalf("status = %d, want 500", ctx.response.status)
	}
	if !json.Valid([]byte(ctx.response.body)) {
		t.Fatalf("error response is not valid JSON: %q", ctx.response.body)
	}
	if ctx.response.contentType != __json_content {
		t.Fatalf("content type = %q, want %q", ctx.response.contentType, __json_content)
	}
}

func TestJsonResultExecutorSkipsBodyWhenResponseStarted(t *testing.T) {
	ctx := newTestContext(methods.GET, "/json")
	ctx.response.started = true
	ctx.response.status = 202
	ctx.response.body = "partial"
	ctx.response.contentType = "text/plain"
	executor := core.New[*JsonResultExecutor]()

	executor.ExecuteAsync(ActionContext{_httpContext: ctx}, core.New[*JsonResult]("ok")).Wait()
	if ctx.response.status != 202 || ctx.response.body != "partial" || ctx.response.contentType != "text/plain" {
		t.Fatalf("started JSON response was modified: status=%d body=%q content-type=%q", ctx.response.status, ctx.response.body, ctx.response.contentType)
	}
	if ctx.response.writeCalls != 0 || ctx.response.completeCalls != 1 {
		t.Fatalf("started JSON writes/completes = %d/%d, want 0/1", ctx.response.writeCalls, ctx.response.completeCalls)
	}
}

func TestJsonResultExecutorPreservesExistingResponseStatus(t *testing.T) {
	ctx := newTestContext(methods.GET, "/json")
	ctx.response.status = 409
	executor := core.New[*JsonResultExecutor]()
	executor.ExecuteAsync(ActionContext{_httpContext: ctx}, core.New[*JsonResult]("conflict")).Wait()
	if ctx.response.status != 409 || ctx.response.body != `"conflict"` {
		t.Fatalf("response = %d %q, want 409 JSON body", ctx.response.status, ctx.response.body)
	}
}

func TestJsonResultExecutorDefaultsUnsetResponseStatus(t *testing.T) {
	ctx := newTestContext(methods.GET, "/json")
	ctx.response.status = 0
	executor := core.New[*JsonResultExecutor]()
	executor.ExecuteAsync(ActionContext{_httpContext: ctx}, core.New[*JsonResult]("ok")).Wait()
	if ctx.response.status != 200 || ctx.response.body != `"ok"` {
		t.Fatalf("response = %d %q, want 200 JSON body", ctx.response.status, ctx.response.body)
	}
}

func TestActionInvokerFailurePathsDoNotPanic(t *testing.T) {
	method, ok := core.TypeOf[*routeController]().GetMethod("Get")
	if !ok {
		t.Fatal("route controller Get method is unavailable")
	}

	uninitialized := &ActionInvoker{}
	ctx := newTestContext(methods.GET, "/invoke")
	if task := uninitialized.InvokeAsync(ctx); task == nil {
		t.Fatal("uninitialized invoker returned a nil task")
	} else {
		task.Wait()
	}
	if ctx.response.status != 500 || !json.Valid([]byte(ctx.response.body)) {
		t.Fatalf("uninitialized invoker response = %d %q", ctx.response.status, ctx.response.body)
	}

	parameterDescriptor := ActionDescriptor{_parameter: parameterFor(t, &parameterController{}, "Query")}
	parameterFailure := &ActionInvoker{
		_descriptor: parameterDescriptor,
		_method:     method,
		_factory:    func(http.IHttpContext, core.ParameterInfo) (any, error) { return nil, errors.New("bad parameter") },
		_activator:  &testActivator{},
	}
	ctx = newTestContext(methods.GET, "/invoke")
	parameterFailure.InvokeAsync(ctx).Wait()
	if ctx.response.status != 400 {
		t.Fatalf("parameter failure status = %d, want 400", ctx.response.status)
	}

	oversizedFailure := &ActionInvoker{
		_descriptor: parameterDescriptor,
		_method:     method,
		_factory:    func(http.IHttpContext, core.ParameterInfo) (any, error) { return nil, http.ErrRequestBodyTooLarge },
		_activator:  &testActivator{},
	}
	ctx = newTestContext(methods.GET, "/invoke")
	oversizedFailure.InvokeAsync(ctx).Wait()
	if ctx.response.status != 413 {
		t.Fatalf("oversized parameter status = %d, want 413", ctx.response.status)
	}

	canceledFailure := &ActionInvoker{
		_descriptor: parameterDescriptor,
		_method:     method,
		_factory:    func(http.IHttpContext, core.ParameterInfo) (any, error) { return nil, errRequestCanceled },
		_activator:  &testActivator{},
	}
	cancelSource := threading.NewCancellationTokenSource()
	defer cancelSource.Dispose()
	cancelSource.Cancel()
	ctx = newTestContext(methods.GET, "/invoke")
	ctx.aborted = cancelSource.Token()
	canceledFailure.InvokeAsync(ctx).Wait()
	if ctx.response.status != 499 || !ctx.response.started || ctx.response.writeCalls != 0 {
		t.Fatalf("canceled parameter response = %d started=%v writes=%d, want 499 completed without body", ctx.response.status, ctx.response.started, ctx.response.writeCalls)
	}

	abortedFailure := &ActionInvoker{
		_descriptor: parameterDescriptor,
		_method:     method,
		_factory:    func(http.IHttpContext, core.ParameterInfo) (any, error) { return nil, errors.New("binding failed") },
		_activator:  &testActivator{},
	}
	ctx = newTestContext(methods.GET, "/invoke")
	ctx.aborted = cancelSource.Token()
	abortedFailure.InvokeAsync(ctx).Wait()
	if ctx.response.status != 499 || ctx.response.writeCalls != 0 {
		t.Fatalf("aborted parameter response = %d writes=%d, want 499 without body", ctx.response.status, ctx.response.writeCalls)
	}

	ctx = newTestContext(methods.GET, "/invoke")
	ctx.aborted = cancelSource.Token()
	ctx.response.started = true
	ctx.response.status = 202
	canceledFailure.InvokeAsync(ctx).Wait()
	if ctx.response.status != 202 || ctx.response.completeCalls != 1 {
		t.Fatalf("canceled started response = %d completes=%d, want 202 with 1 complete", ctx.response.status, ctx.response.completeCalls)
	}

	panicFailure := &ActionInvoker{
		_descriptor: parameterDescriptor,
		_method:     method,
		_factory:    func(http.IHttpContext, core.ParameterInfo) (any, error) { panic("boom") },
		_activator:  &testActivator{},
	}
	ctx = newTestContext(methods.GET, "/invoke")
	panicFailure.InvokeAsync(ctx).Wait()
	if ctx.response.status != 500 || !json.Valid([]byte(ctx.response.body)) {
		t.Fatalf("panic failure response = %d %q", ctx.response.status, ctx.response.body)
	}
}

func TestActionDescriptorRejectsInvalidMethodName(t *testing.T) {
	assertPanicContains(t, "invalid action method name", func() {
		core.New[*ActionDescriptor]("", "", "not-a-function-name", "", methods.GET, core.TypeOf[*routeController](), false, false, false)
	})
}

type formFileActionController struct{}

func (*formFileActionController) Login(form.IFormFileValues) {}

func TestActionDescriptorAllowsFormFileInterfaceParameter(t *testing.T) {
	descriptor := descriptorForAction(core.TypeOf[*formFileActionController](), methods.POST, (&formFileActionController{}).Login)
	if descriptor.Parameter() == nil {
		t.Fatal("form file interface parameter was not retained")
	}
}

func TestActionInvokerSupportsZeroParameterBodyMethods(t *testing.T) {
	tests := []struct {
		name   string
		method methods.HttpMethod
		action any
		want   string
	}{
		{name: "GET", method: methods.GET, action: (&zeroParameterController{}).Get, want: `"get"`},
		{name: "POST", method: methods.POST, action: (&zeroParameterController{}).Post, want: `"post"`},
		{name: "PUT", method: methods.PUT, action: (&zeroParameterController{}).Put, want: `"put"`},
		{name: "PATCH", method: methods.PATCH, action: (&zeroParameterController{}).Patch, want: `"patch"`},
		{name: "DELETE", method: methods.DELETE, action: (&zeroParameterController{}).Delete, want: `"delete"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			descriptor := descriptorForAction(core.TypeOf[*zeroParameterController](), test.method, test.action)
			invoker := &ActionInvoker{
				_descriptor: *descriptor,
				_method:     mustMethod(t, core.TypeOf[*zeroParameterController](), descriptor.Name()),
				_activator:  &zeroParameterActivator{},
			}
			ctx := newTestContext(test.method, "/zero")
			invoker.InvokeAsync(ctx).Wait()
			if ctx.response.status != 200 || ctx.response.body != test.want {
				t.Fatalf("zero-parameter %s response = %d %q, want 200 %s", test.name, ctx.response.status, ctx.response.body, test.want)
			}
		})
	}
}

func TestActionDescriptorKeepsUnderscoreAndUnicodeNames(t *testing.T) {
	descriptor := core.New[*ActionDescriptor]("", "", functionName((&namedActionController{}).Do_Work), "", methods.GET, core.TypeOf[*namedActionController](), false, false, false)
	if descriptor.Name() != "Do_Work" {
		t.Fatalf("action name = %q, want Do_Work", descriptor.Name())
	}
	unicodeDescriptor := core.New[*ActionDescriptor]("", "", functionName((&namedActionController{}).Ünicode), "", methods.GET, core.TypeOf[*namedActionController](), false, false, false)
	if unicodeDescriptor.Name() != "Ünicode" {
		t.Fatalf("unicode action name = %q, want Ünicode", unicodeDescriptor.Name())
	}
}

func TestActionDescriptorSupportsErrorReturn(t *testing.T) {
	descriptor := descriptorForAction(core.TypeOf[*errorActionController](), methods.GET, (&errorActionController{}).Fail)
	if !descriptor.ReturnsError() {
		t.Fatal("error return type was not recognized")
	}
	invoker := &ActionInvoker{
		_descriptor: *descriptor,
		_method:     mustMethod(t, core.TypeOf[*errorActionController](), "Fail"),
		_activator:  &errorActionActivator{},
	}
	ctx := newTestContext(methods.GET, "/fail")
	invoker.InvokeAsync(ctx).Wait()
	if ctx.response.status != 500 || !json.Valid([]byte(ctx.response.body)) {
		t.Fatalf("error action response = %d %q, want 500 JSON", ctx.response.status, ctx.response.body)
	}

	successDescriptor := descriptorForAction(core.TypeOf[*errorActionController](), methods.GET, (&errorActionController{}).Succeed)
	successInvoker := &ActionInvoker{
		_descriptor: *successDescriptor,
		_method:     mustMethod(t, core.TypeOf[*errorActionController](), "Succeed"),
		_activator:  &errorActionActivator{},
	}
	ctx = newTestContext(methods.GET, "/succeed")
	successInvoker.InvokeAsync(ctx).Wait()
	if ctx.response.status != 200 || ctx.response.body != "" {
		t.Fatalf("nil error action response = %d %q, want empty 200", ctx.response.status, ctx.response.body)
	}
}

func TestParameterPolicyRejectsInvalidBindingSourceAtConfiguration(t *testing.T) {
	assertPanicContains(t, "unsupported binding source", func() {
		descriptorForAction(core.TypeOf[*invalidSourceController](), methods.GET, (&invalidSourceController{}).Get)
	})
}

func TestParameterBindingRejectsUnsupportedSourceForMethod(t *testing.T) {
	tests := []struct {
		name   string
		method methods.HttpMethod
		action any
		want   string
	}{
		{name: "GET body", method: methods.GET, action: (&bindingBoundaryController{}).GetBody, want: `unsupported binding source "body" for GET`},
		{name: "HEAD body", method: methods.HEAD, action: (&bindingBoundaryController{}).GetBody, want: `unsupported binding source "body" for HEAD`},
		{name: "DELETE form", method: methods.DELETE, action: (&bindingBoundaryController{}).DeleteForm, want: `unsupported binding source "form" for DELETE`},
		{name: "OPTIONS form", method: methods.OPTIONS, action: (&bindingBoundaryController{}).DeleteForm, want: `unsupported binding source "form" for OPTIONS`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertPanicContains(t, test.want, func() {
				descriptorForAction(core.TypeOf[*bindingBoundaryController](), test.method, test.action)
			})
		})
	}
}

func TestParameterBindingAcceptsBodySourcesForBodyMethods(t *testing.T) {
	for _, method := range []methods.HttpMethod{methods.POST, methods.PUT, methods.PATCH} {
		descriptorForAction(core.TypeOf[*bindingBoundaryController](), method, (&bindingBoundaryController{}).Submit)
	}
}

func TestParameterBindingRejectsUnsupportedQueryAndFormTypesAtConfiguration(t *testing.T) {
	assertPanicContains(t, `field "values" type "[]string" cannot be bound from query`, func() {
		descriptorForAction(core.TypeOf[*bindingBoundaryController](), methods.GET, (&bindingBoundaryController{}).Complex)
	})
	assertPanicContains(t, `field "values" type "[]string" cannot be bound from query`, func() {
		descriptorForAction(core.TypeOf[*bindingBoundaryController](), methods.POST, (&bindingBoundaryController{}).QuerySource)
	})
	assertPanicContains(t, `field "values" type "[]string" cannot be bound from form`, func() {
		descriptorForAction(core.TypeOf[*bindingBoundaryController](), methods.POST, (&bindingBoundaryController{}).FormSource)
	})
	descriptorForAction(core.TypeOf[*bindingBoundaryController](), methods.POST, (&bindingBoundaryController{}).Complex)
}

func TestParameterBindingIgnoresUnexportedFields(t *testing.T) {
	parameter := parameterFor(t, &bindingBoundaryController{}, "Private")
	bindings, err := bindingsFor(parameter)
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 1 || bindings[0].name != "name" {
		t.Fatalf("bindings = %#v, want only the exported name field", bindings)
	}

	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.GET, "/private")
	ctx.request.query = url.Values{"name": {"alice"}, "hidden": {"ignored"}}
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*privateFieldBinding)
	if binding.Name != "alice" || binding.hidden != "" {
		t.Fatalf("query binding = %#v, want exported field only", binding)
	}

	ctx = newTestContext(methods.POST, "/private")
	ctx.request.contentType = []string{APPLICATION_JSON}
	ctx.request.body = &testBodyReader{data: []byte(`{"name":"alice","hidden":"ignored"}`)}
	value, err = policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding = value.(*privateFieldBinding)
	if binding.Name != "alice" || binding.hidden != "" {
		t.Fatalf("JSON binding = %#v, want exported field only", binding)
	}
}

func TestParameterPolicyBindsDefinedPointerAndTextTypes(t *testing.T) {
	parameter := parameterFor(t, &bindingBoundaryController{}, "Extended")
	policy := core.New[*ParameterPolicy]()
	wantTime := time.Date(2026, time.December, 15, 10, 11, 12, 0, time.UTC)

	ctx := newTestContext(methods.GET, "/extended")
	ctx.request.query = url.Values{
		"id":    {"42"},
		"count": {"7"},
		"when":  {"2026-12-15T10:11:12Z"},
	}
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*extendedBinding)
	if binding.ID != customBindingID(42) || binding.Count == nil || *binding.Count != 7 || !binding.When.Equal(wantTime) {
		t.Fatalf("query binding = %#v, want id=42 count=7 when=%s", binding, wantTime)
	}

	ctx.request.query = url.Values{"id": {"1"}}
	value, err = policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding = value.(*extendedBinding)
	if binding.Count != nil {
		t.Fatalf("absent optional pointer = %v, want nil", *binding.Count)
	}
	ctx.request.query["when"] = []string{"not-a-time"}
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), `field "when"`) {
		t.Fatalf("text conversion error = %v, want field context", err)
	}

	ctx = newTestContext(methods.POST, "/extended")
	ctx.request.contentType = []string{APPLICATION_X_WWW_FORM_UNLENCODED}
	ctx.request.hasForm = true
	ctx.request.formValues = &form.Values{Forms: url.Values{
		"id":    {"9"},
		"count": {"3"},
		"when":  {"2026-12-15T10:11:12Z"},
	}}
	value, err = policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding = value.(*extendedBinding)
	if binding.ID != customBindingID(9) || binding.Count == nil || *binding.Count != 3 || !binding.When.Equal(wantTime) {
		t.Fatalf("form binding = %#v, want id=9 count=3 when=%s", binding, wantTime)
	}
}

func TestParameterPolicyKeepsJSONComplexTypes(t *testing.T) {
	parameter := parameterFor(t, &bindingBoundaryController{}, "Complex")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/complex")
	ctx.request.contentType = []string{APPLICATION_JSON}
	ctx.request.body = &testBodyReader{data: []byte(`{"values":["a","b"]}`)}
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*complexSourceBinding)
	if len(binding.Values) != 2 || binding.Values[0] != "a" || binding.Values[1] != "b" {
		t.Fatalf("JSON complex binding = %#v, want [a b]", binding.Values)
	}
}

func TestParameterPolicyIsolatesJSONFromQuerySource(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "JSONBody")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/json")
	ctx.request.contentType = []string{APPLICATION_JSON}
	ctx.request.body = &testBodyReader{data: []byte(`{"id":"not-a-number","name":"alice"}`)}
	ctx.request.query = url.Values{"id": {"7"}}
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*jsonBinding)
	if binding.ID != 7 || binding.Name != "alice" {
		t.Fatalf("query/body isolation = %#v", binding)
	}
}

func TestParameterPolicyJSONFastPathMatchesFallback(t *testing.T) {
	parameter := parameterFor(t, &jsonFastBindingController{}, "Submit")
	bindings, err := bindingsFor(parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := core.New[*ParameterPolicy]().parameterBinding(parameter)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		body       string
		query      url.Values
		fastPath   bool
		wantErr    string
		wantID     int64
		wantName   string
		wantLocal  string
		wantCount  int
		checkCount bool
	}{
		{
			name:       "nested object and punctuation",
			body:       ` {"name":"alice","tags":["a","b"],"meta":{"id":99,"text":"a } b ]"},"count":3} `,
			query:      url.Values{"id": {"7"}},
			fastPath:   true,
			wantID:     7,
			wantName:   "alice",
			wantCount:  3,
			checkCount: true,
		},
		{
			name:     "case insensitive body key",
			body:     `{"NaMe":"alice"}`,
			query:    url.Values{"id": {"7"}},
			fastPath: true,
			wantID:   7,
			wantName: "alice",
		},
		{
			name:     "query conflict case insensitive",
			body:     `{"ID":99,"name":"alice"}`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantID:   7,
			wantName: "alice",
		},
		{
			name:     "query conflict invalid body type",
			body:     `{"id":"bad","name":"alice"}`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantID:   7,
			wantName: "alice",
		},
		{
			name:     "escaped key falls back",
			body:     `{"na\u006de":"alice"}`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantID:   7,
			wantName: "alice",
		},
		{
			name:      "unicode key falls back",
			body:      `{"名字":"中文","name":"alice"}`,
			query:     url.Values{"id": {"7"}},
			fastPath:  false,
			wantID:    7,
			wantName:  "alice",
			wantLocal: "中文",
		},
		{
			name:     "duplicate keys fall back",
			body:     `{"name":"first","name":"second"}`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantID:   7,
			wantName: "second",
		},
		{
			name:     "escaped value",
			body:     `{"name":"a \"}\" b"}`,
			query:    url.Values{"id": {"7"}},
			fastPath: true,
			wantID:   7,
			wantName: "a \"}\" b",
		},
		{
			name:     "whitespace",
			body:     "\n\t{ \"name\" : \"alice\" }\r\n",
			query:    url.Values{"id": {"7"}},
			fastPath: true,
			wantID:   7,
			wantName: "alice",
		},
		{
			name:     "empty object required body field",
			body:     `{}`,
			query:    url.Values{"id": {"7"}},
			fastPath: true,
			wantErr:  `the field "name" is required`,
		},
		{
			name:     "null required body field",
			body:     `{"name":null}`,
			query:    url.Values{"id": {"7"}},
			fastPath: true,
			wantErr:  `the field "name" is required`,
		},
		{
			name:     "missing required query field",
			body:     `{"name":"alice"}`,
			query:    url.Values{},
			fastPath: true,
			wantErr:  `the field "id" is required`,
		},
		{
			name:     "invalid json",
			body:     `{"name":}`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantErr:  "invalid character",
		},
		{
			name:     "trailing data",
			body:     `{"name":"alice"} trailing`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantErr:  "invalid character",
		},
		{
			name:     "top level null",
			body:     `null`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantErr:  "JSON request body must be an object",
		},
		{
			name:     "top level array",
			body:     `[]`,
			query:    url.Values{"id": {"7"}},
			fastPath: false,
			wantErr:  "cannot unmarshal array",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, queryConflict, scanOK := scanJSONBindings([]byte(test.body), bindings)
			if got := scanOK && !queryConflict; got != test.fastPath {
				t.Fatalf("scanJSONBindings fast path = %v, want %v", got, test.fastPath)
			}

			ctx := newTestContext(methods.POST, "/json")
			ctx.request.contentType = []string{APPLICATION_JSON}
			ctx.request.body = &testBodyReader{data: []byte(test.body)}
			ctx.request.query = test.query
			value, fastErr := core.New[*ParameterPolicy]().Create(ctx, parameter)

			fallbackCtx := newTestContext(methods.POST, "/json")
			fallbackCtx.request.contentType = []string{APPLICATION_JSON}
			fallbackCtx.request.query = test.query
			fallbackTarget := binding.newTarget()
			var fallbackState bindingState
			fallbackErr := core.New[*ParameterPolicy]().bindJSONWithFields(fallbackCtx, []byte(test.body), fallbackTarget, bindings, &fallbackState)
			if fallbackErr == nil {
				fallbackErr = validateRequired(bindings, &fallbackState)
			}
			var fallbackValue any
			if fallbackErr == nil {
				fallbackValue = binding.parameterValue(fallbackTarget)
			}

			if (fastErr == nil) != (fallbackErr == nil) {
				t.Fatalf("error mismatch: fast=%v fallback=%v", fastErr, fallbackErr)
			}
			if fastErr != nil {
				if fastErr.Error() != fallbackErr.Error() {
					t.Fatalf("error text mismatch: fast=%v fallback=%v", fastErr, fallbackErr)
				}
				if test.wantErr == "" || !strings.Contains(fastErr.Error(), test.wantErr) {
					t.Fatalf("error = %v, want substring %q", fastErr, test.wantErr)
				}
				return
			}
			if test.wantErr != "" {
				t.Fatalf("expected error containing %q, got nil", test.wantErr)
			}
			if !reflect.DeepEqual(value, fallbackValue) {
				t.Fatalf("fast result = %#v, fallback result = %#v", value, fallbackValue)
			}
			got := value.(*jsonFastBinding)
			if got.ID != test.wantID || got.Name != test.wantName || got.Local != test.wantLocal || got.Trace != "" {
				t.Fatalf("binding = %#v, want id=%d name=%q local=%q trace empty", got, test.wantID, test.wantName, test.wantLocal)
			}
			if test.checkCount && (got.Count == nil || *got.Count != test.wantCount) {
				t.Fatalf("count = %v, want %d", got.Count, test.wantCount)
			}
		})
	}
}

func TestScanJSONBindingsFallsBackOnAmbiguousBodyBindings(t *testing.T) {
	parameter := parameterFor(t, &jsonFastBindingController{}, "Ambiguous")
	bindings, err := bindingsFor(parameter)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := scanJSONBindings([]byte(`{"Name":"bob"}`), bindings); ok {
		t.Fatal("ambiguous JSON bindings must fall back to map decoding")
	}
}

func TestParameterPolicyHonorsRequestCancellation(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "JSONBody")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/json")
	ctx.request.contentType = []string{APPLICATION_JSON}
	source := threading.NewCancellationTokenSource()
	defer source.Dispose()
	ctx.aborted = source.Token()
	reader := &blockingBodyReader{started: make(chan struct{})}
	ctx.request.body = reader

	result := make(chan error, 1)
	go func() {
		_, err := policy.Create(ctx, parameter)
		result <- err
	}()
	select {
	case <-reader.started:
	case <-time.After(time.Second):
		t.Fatal("body read did not start")
	}
	source.Cancel()
	select {
	case err := <-result:
		status, canceled := bindingErrorStatus(classifyBindingError(err))
		if !canceled || status != 499 {
			t.Fatalf("cancellation error = %v, status = %d, canceled = %v", err, status, canceled)
		}
	case <-time.After(time.Second):
		t.Fatal("parameter binding did not return after request cancellation")
	}
}

func TestParameterPolicyHonorsRequestCancellationDuringFormParsing(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "Form")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/form")
	ctx.request.contentType = []string{APPLICATION_X_WWW_FORM_UNLENCODED}
	ctx.request.hasForm = true
	source := threading.NewCancellationTokenSource()
	defer source.Dispose()
	ctx.aborted = source.Token()
	started := make(chan struct{})
	ctx.request.parseHook = func(token *threading.CancellationToken) threading.TaskAny[form.IFormValues] {
		return threading.RunTaskAny(func(...any) form.IFormValues {
			close(started)
			if token != nil {
				<-token.Done()
			}
			return nil
		}, token)
	}

	result := make(chan error, 1)
	go func() {
		_, err := policy.Create(ctx, parameter)
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("form parsing did not start")
	}
	source.Cancel()
	select {
	case err := <-result:
		status, canceled := bindingErrorStatus(classifyBindingError(err))
		if !canceled || status != 499 {
			t.Fatalf("form cancellation error = %v, status = %d, canceled = %v", err, status, canceled)
		}
	case <-time.After(time.Second):
		t.Fatal("form binding did not return after request cancellation")
	}
}

func TestParameterPolicyPropagatesBodyReadResultError(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "JSONBody")
	tests := []struct {
		name       string
		readErr    error
		wantStatus int
	}{
		{name: "oversized", readErr: http.ErrRequestBodyTooLarge, wantStatus: 413},
		{name: "wrapped oversized", readErr: fmt.Errorf("read request body: %w", http.ErrRequestBodyTooLarge), wantStatus: 413},
		{name: "unexpected eof", readErr: io.ErrUnexpectedEOF, wantStatus: 400},
		{name: "timeout", readErr: testTimeoutError{}, wantStatus: 408},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy := core.New[*ParameterPolicy]()
			ctx := newTestContext(methods.POST, "/json")
			ctx.request.contentType = []string{APPLICATION_JSON}
			ctx.request.body = &testBodyReader{readErr: test.readErr}
			_, err := policy.Create(ctx, parameter)
			if !errors.Is(err, test.readErr) {
				t.Fatalf("body read error = %v, want %v", err, test.readErr)
			}
			status, canceled := bindingErrorStatus(classifyBindingError(err))
			if canceled || status != test.wantStatus {
				t.Fatalf("binding error status = %d canceled=%v, want %d false", status, canceled, test.wantStatus)
			}
		})
	}
}

func TestViewResultExecutorRejectsEscapingSymlinkAndStartedErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "views", "route"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.html"), []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "secret.html"), filepath.Join(root, "views", "route", "link.html")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	descriptor := testDescriptor("", "", methods.GET, (&routeController{}).Get)
	executor := core.New[*ViewResultExecutor]()
	view := core.New[*ViewResult]("link")
	ctx := viewContext(t, root)
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, view).Wait()
	if ctx.response.status != 400 || strings.Contains(ctx.response.body, "TOP-SECRET") {
		t.Fatalf("symlink response = %d %q, want 400 without file content", ctx.response.status, ctx.response.body)
	}

	ctx = viewContext(t, root)
	ctx.response.started = true
	ctx.response.status = 202
	ctx.response.body = "partial"
	missing := core.New[*ViewResult]("missing")
	executor.ExecuteAsync(ActionContext{_descriptor: descriptor, _httpContext: ctx}, missing).Wait()
	if ctx.response.status != 202 || ctx.response.body != "partial" {
		t.Fatalf("started response was modified: %d %q", ctx.response.status, ctx.response.body)
	}
}

func TestResultWritersPropagateRequestToken(t *testing.T) {
	source := threading.NewCancellationTokenSource()
	defer source.Dispose()
	ctx := newTestContext(methods.GET, "/json")
	ctx.aborted = source.Token()
	result := core.New[*JsonResult]("ok")
	executor := core.New[*JsonResultExecutor]()
	executor.ExecuteAsync(ActionContext{_httpContext: ctx}, result).Wait()
	if ctx.response.token != source.Token() {
		t.Fatal("JSON result did not propagate the request cancellation token")
	}

	ctx = newTestContext(methods.GET, "/json")
	ctx.aborted = source.Token()
	writeJSONError(ctx, 400, "bad", nil).Wait()
	if ctx.response.token != source.Token() {
		t.Fatal("JSON error result did not propagate the request cancellation token")
	}
}

func TestAddEndpointRejectsDuplicateMethodAndPath(t *testing.T) {
	sources, routingProvider := newTestEndpointDataSource()
	app := &recordingApplicationBuilder{provider: newTestEndpointProvider(sources, routingProvider)}
	routeBuilder := core.New[*DefaultEndpointRouteBuilder](app)
	first := descriptorForAction(core.TypeOf[*zeroParameterController](), methods.GET, (&zeroParameterController{}).Get)
	second := core.New[*ActionDescriptor]("", "/dup", functionName((&namedActionController{}).Do_Work), "", methods.GET, core.TypeOf[*namedActionController](), false, false, false)
	handler := func(http.IHttpContext) threading.Task { return threading.CompletedTask() }
	routeBuilder.addEndpoint("/dup", handler, methods.GET, routeBuilder.newEndpointMetadata(first), first)
	assertPanicContains(t, "duplicate MVC endpoint", func() {
		routeBuilder.addEndpoint("/dup", handler, methods.GET, routeBuilder.newEndpointMetadata(second), second)
	})
}

func TestActionAuthorizationOverridesAnonymousController(t *testing.T) {
	descriptor := descriptorForAction(core.TypeOf[*anonymousController](), methods.GET, (&anonymousController{}).Get)
	descriptor.SetAllowAnonymousOverride(false)
	descriptor.Authorization(uint(authorization.AllowAnonymous), "")
	if descriptor.AuthorizationType() != uint(authorization.Default) {
		t.Fatalf("authorization type = %d, want Default", descriptor.AuthorizationType())
	}
}

func TestDefaultControllerActivatorResolvesAndReleasesCorrectly(t *testing.T) {
	cache := core.New[*DefaultTypeActivatorCache]()
	activator := core.New[*DefaultControllerActivator](cache)
	controllerType := core.TypeOf[*lifecycleController]()

	resolved := &lifecycleController{}
	provider := &fixedServiceProvider{services: map[uint32]any{controllerType.Guid(): resolved}}
	ctx := newTestContext(methods.GET, "/lifecycle")
	ctx.services = provider
	if got := activator.Create(ctx, controllerType); got != resolved {
		t.Fatal("registered controller was not resolved from request services")
	}
	activator.Release(ctx, resolved)
	if resolved.closed.Load() != 0 {
		t.Fatal("scope-owned controller must not be released by MVC")
	}

	provider = &fixedServiceProvider{services: make(map[uint32]any)}
	ctx = newTestContext(methods.GET, "/lifecycle")
	ctx.services = provider
	created := activator.Create(ctx, controllerType)
	if created == nil {
		t.Fatal("activator did not create an unregistered controller")
	}
	activator.Release(ctx, created)
	if created.(*lifecycleController).closed.Load() != 1 {
		t.Fatal("MVC-owned controller was not disposed exactly once")
	}

	provider = &fixedServiceProvider{services: make(map[uint32]any)}
	ctx = newTestContext(methods.GET, "/lifecycle-owned")
	ctx.services = provider
	owned, isOwned := activator.CreateOwned(ctx, controllerType)
	if owned == nil || !isOwned {
		t.Fatalf("owned creation = %v, owned=%v, want created controller", owned, isOwned)
	}
	if len(ctx.items) != 0 {
		t.Fatalf("owned creation touched context items: %#v", ctx.items)
	}
	activator.ReleaseOwned(owned)
	if owned.(*lifecycleController).closed.Load() != 1 {
		t.Fatal("ReleaseOwned did not dispose MVC-owned controller")
	}
}

type routeController struct{}

func (*routeController) Get()   {}
func (*routeController) Other() {}

type HomeController struct{}

func (*HomeController) Index() {}

type keywordActionController struct{}

func (*keywordActionController) Login()           {}
func (*keywordActionController) GetCorsPolicy()   {}
func (*keywordActionController) RoutingInfo()     {}
func (*keywordActionController) AuthorizeUser()   {}
func (*keywordActionController) ReadHttpContext() {}

type CorsKeywordController struct{}

func (*CorsKeywordController) Login() {}

type reservedActionController struct{}

func (*reservedActionController) HttpContext() {}
func (*reservedActionController) Authorize()   {}
func (*reservedActionController) Cors()        {}
func (*reservedActionController) Routing()     {}

type queryBinding struct {
	Name   string  `json:"name" required:"true"`
	Age    int     `json:"age" required:"true"`
	Score  float64 `json:"score"`
	Active bool    `json:"active"`
	ID     uint64  `json:"id" from:"query" required:"true"`
}

type jsonBinding struct {
	Name   string  `json:"name" required:"true"`
	Age    int     `json:"age"`
	Score  float64 `json:"score"`
	Active bool    `json:"active"`
	ID     uint64  `json:"id" from:"query" required:"true"`
}

type formBinding struct {
	Name string `json:"name" required:"true"`
}

type valueBinding struct {
	Name string `json:"name" required:"true"`
	ID   uint64 `json:"id" from:"query" required:"true"`
}

type customBindingID int64

type extendedBinding struct {
	ID    customBindingID `json:"id" required:"true"`
	Count *int            `json:"count"`
	When  time.Time       `json:"when"`
}

type privateFieldBinding struct {
	Name   string `json:"name" required:"true"`
	hidden string `required:"true"`
}

type bodySourceBinding struct {
	Value string `json:"value" from:"body"`
}

type formSourceBinding struct {
	Value string `json:"value" from:"form"`
}

type allSourcesBinding struct {
	Query string `json:"query" from:"query"`
	Form  string `json:"form" from:"form"`
	Body  string `json:"body" from:"body"`
}

type complexSourceBinding struct {
	Values []string `json:"values"`
}

type queryComplexSourceBinding struct {
	Values []string `json:"values" from:"query"`
}

type formComplexSourceBinding struct {
	Values []string `json:"values" from:"form"`
}

type bindingBoundaryController struct{}

func (*bindingBoundaryController) Extended(*extendedBinding)              {}
func (*bindingBoundaryController) Private(*privateFieldBinding)           {}
func (*bindingBoundaryController) GetBody(*bodySourceBinding)             {}
func (*bindingBoundaryController) DeleteForm(*formSourceBinding)          {}
func (*bindingBoundaryController) Submit(*allSourcesBinding)              {}
func (*bindingBoundaryController) Complex(*complexSourceBinding)          {}
func (*bindingBoundaryController) QuerySource(*queryComplexSourceBinding) {}
func (*bindingBoundaryController) FormSource(*formComplexSourceBinding)   {}

type parameterController struct{}

func (*parameterController) Query(*queryBinding)     {}
func (*parameterController) JSONBody(*jsonBinding)   {}
func (*parameterController) Form(*formBinding)       {}
func (*parameterController) ValueQuery(valueBinding) {}

type jsonFastBinding struct {
	ID    int64          `json:"id" from:"query" required:"true"`
	Trace string         `json:"trace" from:"query"`
	Name  string         `json:"name" required:"true"`
	Tags  []string       `json:"tags"`
	Meta  map[string]any `json:"meta"`
	Count *int           `json:"count"`
	Local string         `json:"名字"`
}

func (t *jsonFastBinding) Ctor() {
	t.Trace = "ctor-trace"
	t.Name = "ctor-name"
}

type ambiguousJSONBinding struct {
	Name    string `json:"name"`
	NameAlt string `json:"Name"`
}

type jsonFastBindingController struct{}

func (*jsonFastBindingController) Submit(*jsonFastBinding)         {}
func (*jsonFastBindingController) Ambiguous(*ambiguousJSONBinding) {}

type testContext struct {
	http.IHttpContext
	request  *testRequest
	response *testResponse
	features features.IFeatureCollection
	aborted  *threading.CancellationToken
	services core.IServiceProvider
	items    map[any]any
}

func (t *testContext) Request() http.IHttpRequest            { return t.request }
func (t *testContext) Response() http.IHttpResponse          { return t.response }
func (t *testContext) Features() features.IFeatureCollection { return t.features }
func (t *testContext) RequestAborted() core.Property[*threading.CancellationToken] {
	return core.PropertyFactory(func() *threading.CancellationToken { return t.aborted }, func(value *threading.CancellationToken) { t.aborted = value })
}
func (t *testContext) RequestServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider { return t.services }, func(value core.IServiceProvider) { t.services = value })
}
func (t *testContext) Items() map[any]any { return t.items }
func (t *testContext) GetItem(key any) (any, bool) {
	value, ok := t.items[key]
	return value, ok
}
func (t *testContext) SetItem(key, value any) { t.items[key] = value }
func (t *testContext) RemoveItem(key any)     { delete(t.items, key) }

type testRequest struct {
	http.IHttpRequest
	method      methods.HttpMethod
	path        string
	query       url.Values
	contentType []string
	body        http.IBodyReader
	formValues  form.IFormValues
	parseTask   threading.TaskAny[form.IFormValues]
	parseHook   func(*threading.CancellationToken) threading.TaskAny[form.IFormValues]
	hasForm     bool
	length      int64
}

func (t *testRequest) Method() core.Property[methods.HttpMethod] {
	return core.PropertyFactory(func() methods.HttpMethod { return t.method }, func(value methods.HttpMethod) { t.method = value })
}
func (t *testRequest) Path() core.Property[string] {
	return core.PropertyFactory(func() string { return t.path }, func(value string) { t.path = value })
}
func (t *testRequest) Query() core.Property[map[string][]string] {
	return core.PropertyFactory(func() map[string][]string { return t.query }, func(value map[string][]string) { t.query = value })
}
func (t *testRequest) ContentType() core.Property[[]string] {
	return core.PropertyFactory(func() []string { return t.contentType }, func(value []string) { t.contentType = value })
}
func (t *testRequest) ContentLength() core.Property[int64] {
	return core.PropertyFactory(func() int64 { return t.length }, func(value int64) { t.length = value })
}
func (t *testRequest) Body() core.Property[http.IBodyReader] {
	return core.PropertyFactory(func() http.IBodyReader { return t.body }, func(value http.IBodyReader) { t.body = value })
}
func (t *testRequest) Form() core.Property[form.IFormValues] {
	return core.PropertyFactory(func() form.IFormValues { return t.formValues }, func(value form.IFormValues) { t.formValues = value })
}
func (t *testRequest) ParseFormAsync(token *threading.CancellationToken) threading.TaskAny[form.IFormValues] {
	if t.parseHook != nil {
		return t.parseHook(token)
	}
	if t.parseTask != nil {
		return t.parseTask
	}
	return threading.FromResult(t.formValues)
}
func (t *testRequest) HasFormContentType() bool { return t.hasForm }
func (t *testRequest) Protocol() core.Property[string] {
	return core.PropertyFactory(func() string { return "HTTP/1.1" }, func(string) {})
}
func (t *testRequest) Host() core.Property[string] {
	return core.PropertyFactory(func() string { return "test" }, func(string) {})
}

type testResponse struct {
	http.IHttpResponse
	status        int
	body          string
	contentType   string
	started       bool
	token         *threading.CancellationToken
	writeCalls    int
	completeCalls int
}

func (t *testResponse) StatusCode() core.Property[int] {
	return core.PropertyFactory(func() int { return t.status }, func(value int) { t.status = value })
}
func (t *testResponse) HasStarted() bool { return t.started }
func (t *testResponse) WriteAsync(content, contentType, _ string, token *threading.CancellationToken) threading.Task {
	t.writeCalls++
	t.body = content
	t.contentType = contentType
	t.token = token
	t.started = true
	return threading.CompletedTask()
}
func (t *testResponse) CompleteAsync() threading.Task {
	t.completeCalls++
	t.started = true
	return threading.CompletedTask()
}

type testBodyReader struct {
	data    []byte
	readErr error
}

func (t *testBodyReader) Read(p []byte) (int, error) { return copy(p, t.data), nil }
func (t *testBodyReader) ReadAsync(destination *[]byte, cancellationToken *threading.CancellationToken) threading.TaskAny[error] {
	return threading.RunTaskAny(func(states ...any) error {
		target := states[0].(*[]byte)
		*target = append([]byte(nil), t.data...)
		return t.readErr
	}, cancellationToken, destination)
}
func (t *testBodyReader) ReadToEnd() ([]byte, error) { return t.data, nil }
func (t *testBodyReader) Seekable() bool             { return true }
func (t *testBodyReader) Seek()                      {}

type testStaticFileFeature struct {
	root string
}

func (t *testStaticFileFeature) ContentRootPath() string { return t.root }
func (t *testStaticFileFeature) WebRootPath() string     { return filepath.Join(t.root, "wwwroot") }

type testActivator struct{}

func (*testActivator) Create(http.IHttpContext, core.Type) any { return nil }

func newTestContext(method methods.HttpMethod, path string) *testContext {
	collection := core.New[*features.FeatureCollection]()
	return &testContext{
		request: &testRequest{
			method: method,
			path:   path,
			query:  make(url.Values),
		},
		response: &testResponse{status: 200},
		features: collection,
		items:    make(map[any]any),
	}
}

func newTestEndpointDataSource() (absrouting.IEndpointDataSource, core.IServiceProvider) {
	services := core.New[*ginject.ServiceCollection]()
	services.AddsSingletonByInstance(core.TypeOf[hosting.IApplicationLifetime](), newRoutingTestApplicationLifetime())
	routing.AddRouting(services)
	provider := services.BuildServiceProvider()
	return ginject.GetRequiredService[absrouting.IEndpointDataSource](provider), provider
}

func newTestEndpointProvider(sources absrouting.IEndpointDataSource, routingProvider core.IServiceProvider) *fixedServiceProvider {
	return &fixedServiceProvider{services: map[uint32]any{
		core.TypeOf[absrouting.IEndpointDataSource]().Guid(): sources,
	}, fallback: routingProvider}
}

type routingTestApplicationLifetime struct {
	started *threading.CancellationTokenSource
}

func newRoutingTestApplicationLifetime() *routingTestApplicationLifetime {
	return &routingTestApplicationLifetime{started: threading.NewCancellationTokenSource()}
}

func (t *routingTestApplicationLifetime) ApplicationStarted() *threading.CancellationToken {
	return t.started.Token()
}

func (t *routingTestApplicationLifetime) ApplicationStopping() *threading.CancellationToken {
	return t.started.Token()
}

func (t *routingTestApplicationLifetime) ApplicationStopped() *threading.CancellationToken {
	return t.started.Token()
}

func (*routingTestApplicationLifetime) StopApplication() {}

func viewContext(t *testing.T, root string) *testContext {
	t.Helper()
	ctx := newTestContext(methods.GET, "/route/get")
	features.Set[features.IHttpStaticFileFeature](&testStaticFileFeature{root: root}, ctx.features)
	return ctx
}

func testDescriptor(group, path string, method methods.HttpMethod, action any) *ActionDescriptor {
	return core.New[*ActionDescriptor](group, path, functionName(action), "", method, core.TypeOf[*routeController](), false, false, false)
}

func parameterFor(t *testing.T, controller any, methodName string) core.ParameterInfo {
	t.Helper()
	method, ok := core.GetType(controller).GetMethod(methodName)
	if !ok {
		t.Fatalf("method %s is unavailable", methodName)
	}
	parameters := method.GetParameters(true)
	if len(parameters) != 1 {
		t.Fatalf("method %s parameter count = %d, want 1", methodName, len(parameters))
	}
	return parameters[0]
}

func assertPanicContains(t *testing.T, want string, action func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		if !strings.Contains(recovered.(string), want) {
			t.Fatalf("panic = %q, want substring %q", recovered, want)
		}
	}()
	action()
}

func descriptorForAction(controllerType core.Type, method methods.HttpMethod, action any) *ActionDescriptor {
	return core.New[*ActionDescriptor]("", "", functionName(action), "", method, controllerType, false, false, false)
}

func mustMethod(t *testing.T, typ core.Type, name string) core.MethodInfo {
	t.Helper()
	method, ok := typ.GetMethod(name)
	if !ok {
		t.Fatalf("method %s is unavailable", name)
	}
	return method
}

type zeroParameterController struct {
	_context http.IHttpContext
}

func (t *zeroParameterController) HttpContext() core.Property[http.IHttpContext] {
	return core.PropertyFactory(func() http.IHttpContext { return t._context }, func(value http.IHttpContext) { t._context = value })
}
func (*zeroParameterController) Authorize() (authorization.AuthorizeType, string) {
	return authorization.Default, ""
}
func (*zeroParameterController) Cors() (string, bool) { return "", false }
func (*zeroParameterController) Get() string          { return "get" }
func (*zeroParameterController) Post() string         { return "post" }
func (*zeroParameterController) Put() string          { return "put" }
func (*zeroParameterController) Patch() string {
	return "patch"
}
func (*zeroParameterController) Delete() string { return "delete" }

type zeroParameterActivator struct{}

func (*zeroParameterActivator) Create(http.IHttpContext, core.Type) any {
	return &zeroParameterController{}
}

type errorActionController struct {
	_context http.IHttpContext
}

func (t *errorActionController) HttpContext() core.Property[http.IHttpContext] {
	return core.PropertyFactory(func() http.IHttpContext { return t._context }, func(value http.IHttpContext) { t._context = value })
}
func (*errorActionController) Authorize() (authorization.AuthorizeType, string) {
	return authorization.Default, ""
}
func (*errorActionController) Cors() (string, bool) { return "", false }
func (*errorActionController) Fail() error          { return errors.New("business failure") }
func (*errorActionController) Succeed() error {
	return nil
}

type errorActionActivator struct{}

func (*errorActionActivator) Create(http.IHttpContext, core.Type) any {
	return &errorActionController{}
}

type namedActionController struct{}

func (*namedActionController) Do_Work() {}
func (*namedActionController) Do()      {}
func (*namedActionController) Ünicode() {}

type invalidBinding struct {
	Name string `json:"name" from:"header"`
}

type invalidSourceController struct{}

func (*invalidSourceController) Get(*invalidBinding) {}

type anonymousController struct {
	_context http.IHttpContext
}

func (t *anonymousController) HttpContext() core.Property[http.IHttpContext] {
	return core.PropertyFactory(func() http.IHttpContext { return t._context }, func(value http.IHttpContext) { t._context = value })
}
func (*anonymousController) Authorize() (authorization.AuthorizeType, string) {
	return authorization.AllowAnonymous, ""
}
func (*anonymousController) Cors() (string, bool) { return "", false }
func (*anonymousController) Get()                 {}

type lifecycleController struct {
	closed atomic.Int32
}

func (t *lifecycleController) Dispose() {
	t.closed.Add(1)
}

type fixedServiceProvider struct {
	services       map[uint32]any
	createInstance func(core.Type, ...any) any
	fallback       core.IServiceProvider
}

type recordingApplicationBuilder struct {
	http.IApplicationBuilder
	provider   core.IServiceProvider
	newCalls   int
	buildCalls int
}

func (t *recordingApplicationBuilder) ApplicationServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider { return t.provider }, func(core.IServiceProvider) {})
}

func (t *recordingApplicationBuilder) New() http.IApplicationBuilder {
	t.newCalls++
	return t
}

func (t *recordingApplicationBuilder) Build() http.RequestHandler {
	t.buildCalls++
	return nil
}

type testActionInvoker struct {
	invoke func(http.IHttpContext) threading.Task
}

func (t *testActionInvoker) InvokeAsync(ctx http.IHttpContext) threading.Task {
	return t.invoke(ctx)
}

func (t *fixedServiceProvider) GetService(serviceType core.Type) any {
	if t == nil || serviceType == nil {
		return nil
	}
	if value, ok := t.services[serviceType.Guid()]; ok {
		return value
	}
	if t.fallback != nil {
		return t.fallback.GetService(serviceType)
	}
	return nil
}
func (t *fixedServiceProvider) GetRequiredService(serviceType core.Type) any {
	return t.GetService(serviceType)
}
func (*fixedServiceProvider) CreateScope() core.IServiceScope { return nil }
func (t *fixedServiceProvider) CreateInstance(serviceType core.Type, args ...any) any {
	if t == nil || t.createInstance == nil {
		return nil
	}
	return t.createInstance(serviceType, args...)
}

type blockingBodyReader struct {
	started chan struct{}
}

type testTimeoutError struct{}

func (testTimeoutError) Error() string   { return "read timeout" }
func (testTimeoutError) Timeout() bool   { return true }
func (testTimeoutError) Temporary() bool { return true }

func (*blockingBodyReader) Read([]byte) (int, error) { return 0, nil }
func (t *blockingBodyReader) ReadAsync(destination *[]byte, cancellationToken *threading.CancellationToken) threading.TaskAny[error] {
	return threading.RunTaskAny(func(states ...any) error {
		close(t.started)
		if cancellationToken == nil {
			return errors.New("missing cancellation token")
		}
		<-cancellationToken.Done()
		return nil
	}, cancellationToken, destination)
}
func (*blockingBodyReader) ReadToEnd() ([]byte, error) { return nil, nil }
func (*blockingBodyReader) Seekable() bool             { return false }
func (*blockingBodyReader) Seek()                      {}
