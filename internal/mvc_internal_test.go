// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/threading"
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

func TestNewEndpointMetadataUsesNormalizedDisplayName(t *testing.T) {
	controller := &routeController{}
	descriptor := testDescriptor("", "", methods.GET, controller.Get)
	descriptor.Authorization(2, "policy")
	metadata := newEndpointMetadata("/api/users/", descriptor)
	authorization := metadata.Get("/api/users")
	if len(authorization) != 2 {
		t.Fatalf("authorization metadata length = %d, want 2", len(authorization))
	}
	if authorization[0] != uint(2) || authorization[1] != "policy" {
		t.Fatalf("authorization metadata = %#v", authorization)
	}
	if metadata.Get("/api/users/") != nil {
		t.Fatal("metadata must not be stored under an unnormalized endpoint path")
	}
	if metadata.Get("__cors_metadata") == nil || metadata.Get("__api_explorer_settings") == nil {
		t.Fatal("CORS and API explorer metadata must be present")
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
	if ctx.response.status == 400 || !ctx.response.started {
		t.Fatalf("canceled parameter response = %d started=%v, want completed response without 400", ctx.response.status, ctx.response.started)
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

func TestParameterPolicyRejectsOversizedBody(t *testing.T) {
	parameter := parameterFor(t, &parameterController{}, "JSONBody")
	policy := core.New[*ParameterPolicy]()
	policy.SetMaxRequestBodySize(4)
	ctx := newTestContext(methods.POST, "/json")
	ctx.request.contentType = []string{APPLICATION_JSON}
	ctx.request.body = &testBodyReader{data: []byte(`{"name":"too-large"}`)}
	_, err := policy.Create(ctx, parameter)
	if !errors.Is(err, http.ErrRequestBodyTooLarge) {
		t.Fatalf("oversized body error = %v, want ErrRequestBodyTooLarge", err)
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
	sources := core.New[*routing.EndpointDataSource]()
	first := descriptorForAction(core.TypeOf[*zeroParameterController](), methods.GET, (&zeroParameterController{}).Get)
	second := core.New[*ActionDescriptor]("", "/dup", functionName((&namedActionController{}).Do_Work), "", methods.GET, core.TypeOf[*namedActionController](), false, false, false)
	handler := func(http.IHttpContext) threading.Task { return threading.CompletedTask() }
	addEndpoint(sources, "/dup", handler, methods.GET, newEndpointMetadata("/dup", first), first)
	assertPanicContains(t, "duplicate MVC endpoint", func() {
		addEndpoint(sources, "/dup", handler, methods.GET, newEndpointMetadata("/dup", second), second)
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
		t.Fatal("MVC-owned controller was not closed exactly once")
	}
}

type routeController struct{}

func (*routeController) Get()   {}
func (*routeController) Other() {}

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

type parameterController struct{}

func (*parameterController) Query(*queryBinding)     {}
func (*parameterController) JSONBody(*jsonBinding)   {}
func (*parameterController) Form(*formBinding)       {}
func (*parameterController) ValueQuery(valueBinding) {}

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
	status      int
	body        string
	contentType string
	started     bool
	token       *threading.CancellationToken
}

func (t *testResponse) StatusCode() core.Property[int] {
	return core.PropertyFactory(func() int { return t.status }, func(value int) { t.status = value })
}
func (t *testResponse) HasStarted() bool { return t.started }
func (t *testResponse) WriteAsync(content, contentType, _ string, token *threading.CancellationToken) threading.Task {
	t.body = content
	t.contentType = contentType
	t.token = token
	t.started = true
	return threading.CompletedTask()
}
func (t *testResponse) CompleteAsync() threading.Task {
	t.started = true
	return threading.CompletedTask()
}

type testBodyReader struct {
	data []byte
}

func (t *testBodyReader) Read(p []byte) (int, error) { return copy(p, t.data), nil }
func (t *testBodyReader) ReadAsync(destination *[]byte, cancellationToken *threading.CancellationToken) threading.TaskAny[error] {
	return threading.RunTaskAny(func(states ...any) error {
		target := states[0].(*[]byte)
		*target = append([]byte(nil), t.data...)
		return nil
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
func (*zeroParameterController) Cors() string { return "" }
func (*zeroParameterController) Get() string  { return "get" }
func (*zeroParameterController) Post() string { return "post" }
func (*zeroParameterController) Put() string  { return "put" }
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
func (*errorActionController) Cors() string { return "" }
func (*errorActionController) Fail() error  { return errors.New("business failure") }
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
func (*anonymousController) Cors() string { return "" }
func (*anonymousController) Get()         {}

type lifecycleController struct {
	closed atomic.Int32
}

func (t *lifecycleController) Close() error {
	t.closed.Add(1)
	return nil
}

type fixedServiceProvider struct {
	services map[uint32]any
}

func (t *fixedServiceProvider) GetService(serviceType core.Type) any {
	if t == nil || serviceType == nil {
		return nil
	}
	return t.services[serviceType.Guid()]
}
func (t *fixedServiceProvider) GetRequiredService(serviceType core.Type) any {
	return t.GetService(serviceType)
}
func (*fixedServiceProvider) CreateScope() core.IServiceScope { return nil }
func (*fixedServiceProvider) CreateInstance(core.Type, ...any) any {
	return nil
}

type blockingBodyReader struct {
	started chan struct{}
}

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
