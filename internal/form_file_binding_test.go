// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/threading"
)

type multipartBindingPayload struct {
	Title    string                                        `json:"title" from:"form" required:"true"`
	Upload   form.IFormFile                                `json:"upload" from:"form" required:"true"`
	Optional form.IFormFile                                `json:"optional" from:"form"`
	Uploads  []form.IFormFile                              `json:"uploads" from:"form"`
	Readonly collection.ReadonlyCollection[form.IFormFile] `json:"readonly" from:"form"`
}

type multipartOptionalPayload struct {
	Title  string         `json:"title" from:"form" required:"true"`
	Upload form.IFormFile `json:"upload" from:"form"`
}

type queryFormFilePayload struct {
	Upload form.IFormFile `json:"upload" from:"query"`
}

type defaultFormFilePayload struct {
	Upload form.IFormFile `json:"upload"`
}

type routeFormFilePayload struct {
	Upload form.IFormFile `json:"upload" from:"route"`
}

type multipartBindingController struct{}

func (*multipartBindingController) Upload(*multipartBindingPayload)    {}
func (*multipartBindingController) Optional(*multipartOptionalPayload) {}
func (*multipartBindingController) Query(*queryFormFilePayload)        {}
func (*multipartBindingController) Default(*defaultFormFilePayload)    {}
func (*multipartBindingController) Route(*routeFormFilePayload)        {}

func TestActionDescriptorValidatesFormFileStructureFields(t *testing.T) {
	descriptorForAction(core.TypeOf[*multipartBindingController](), methods.POST, (&multipartBindingController{}).Upload)
	descriptorForAction(core.TypeOf[*multipartBindingController](), methods.PUT, (&multipartBindingController{}).Upload)
	descriptorForAction(core.TypeOf[*multipartBindingController](), methods.PATCH, (&multipartBindingController{}).Upload)

	assertPanicContains(t, `field "upload" type "form.IFormFile" cannot be bound from query`, func() {
		descriptorForAction(core.TypeOf[*multipartBindingController](), methods.GET, (&multipartBindingController{}).Default)
	})
	assertPanicContains(t, `field "upload" type "form.IFormFile" cannot be bound from query`, func() {
		descriptorForAction(core.TypeOf[*multipartBindingController](), methods.POST, (&multipartBindingController{}).Query)
	})
	assertPanicContains(t, `field "upload" type "form.IFormFile" cannot be bound from route`, func() {
		descriptorForAction(core.TypeOf[*multipartBindingController](), methods.POST, (&multipartBindingController{}).Route)
	})
}

func TestParameterPolicyBindsMultipartStructureFields(t *testing.T) {
	first := newTestFormFile("first.txt", "first-body")
	second := newTestFormFile("second.txt", "second-body")
	values := newTestMultipartFormValues(
		url.Values{"title": {"multipart-title"}},
		map[string][]form.IFormFile{
			"upload":   {first},
			"uploads":  {first, second},
			"readonly": {second},
		},
	)
	ctx := newTestContext(methods.POST, "/multipart")
	ctx.request.contentType = []string{MULTIPART_FORM_DATA + "; boundary=test"}
	ctx.request.hasForm = true
	ctx.request.formValues = values

	policy := core.New[*ParameterPolicy]()
	parameter := parameterFor(t, &multipartBindingController{}, "Upload")
	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	payload := value.(*multipartBindingPayload)
	if payload.Title != "multipart-title" {
		t.Fatalf("title = %q", payload.Title)
	}
	if payload.Upload == nil || payload.Upload.FileHeader().Filename != "first.txt" {
		t.Fatalf("upload = %#v", payload.Upload)
	}
	if payload.Optional != nil {
		t.Fatalf("missing optional file = %#v, want nil", payload.Optional)
	}
	if len(payload.Uploads) != 2 || payload.Uploads[0] != first || payload.Uploads[1] != second {
		t.Fatalf("uploads = %#v", payload.Uploads)
	}
	if payload.Readonly == nil || payload.Readonly.Count() != 1 || payload.Readonly.ToArray()[0] != second {
		t.Fatalf("readonly files = %#v", payload.Readonly)
	}
	if values.removeCalls.Load() != 0 {
		t.Fatalf("parameter binding released files prematurely: %d", values.removeCalls.Load())
	}

	optionalValues := newTestMultipartFormValues(
		url.Values{"title": {"without-upload"}},
		nil,
	)
	ctx = newTestContext(methods.POST, "/multipart")
	ctx.request.contentType = []string{MULTIPART_FORM_DATA}
	ctx.request.hasForm = true
	ctx.request.formValues = optionalValues
	parameter = parameterFor(t, &multipartBindingController{}, "Optional")
	value, err = policy.Create(ctx, parameter)
	if err != nil {
		t.Fatalf("optional file binding failed: %v", err)
	}
	if value.(*multipartOptionalPayload).Upload != nil {
		t.Fatal("missing optional file must remain nil")
	}
}

func TestParameterPolicyRejectsMultipartFileStructureErrors(t *testing.T) {
	policy := core.New[*ParameterPolicy]()
	parameter := parameterFor(t, &multipartBindingController{}, "Upload")

	missingValues := newTestMultipartFormValues(url.Values{"title": {"missing"}}, nil)
	ctx := newTestContext(methods.POST, "/multipart")
	ctx.request.contentType = []string{MULTIPART_FORM_DATA}
	ctx.request.hasForm = true
	ctx.request.formValues = missingValues
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "upload") {
		t.Fatalf("required file error = %v", err)
	}

	ctx = newTestContext(methods.POST, "/multipart")
	ctx.request.contentType = []string{APPLICATION_X_WWW_FORM_UNLENCODED}
	ctx.request.hasForm = true
	ctx.request.formValues = newTestMultipartFormValues(url.Values{"title": {"urlencoded"}}, nil)
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), "multipart/form-data") {
		t.Fatalf("urlencoded file error = %v", err)
	}
}

func TestActionInvokerReleasesMultipartFilesAfterResultLifecycle(t *testing.T) {
	policy := core.New[*ParameterPolicy]()

	t.Run("synchronous result", func(t *testing.T) {
		values := completeTestMultipartValues()
		ctx := multipartActionContext(values)
		controller := &multipartResultController{result: "ok"}
		invoker, descriptor := newMultipartActionInvoker(t, controller, policy.Create)
		invoker.InvokeAsync(ctx).Wait()
		if ctx.response.status != 200 || ctx.response.body != `"ok"` {
			t.Fatalf("response = %d %q", ctx.response.status, ctx.response.body)
		}
		if values.removeCalls.Load() != 1 {
			t.Fatalf("remove calls = %d, want 1", values.removeCalls.Load())
		}
		if descriptor.Parameter() == nil {
			t.Fatal("parameter metadata was not retained")
		}
	})

	t.Run("binding failure", func(t *testing.T) {
		values := newTestMultipartFormValues(url.Values{"title": {"missing"}}, nil)
		ctx := multipartActionContext(values)
		controller := &multipartResultController{result: "ok"}
		invoker, _ := newMultipartActionInvoker(t, controller, policy.Create)
		invoker.InvokeAsync(ctx).Wait()
		if ctx.response.status != 400 {
			t.Fatalf("binding failure status = %d", ctx.response.status)
		}
		if values.removeCalls.Load() != 1 {
			t.Fatalf("remove calls = %d, want 1", values.removeCalls.Load())
		}
	})

	t.Run("asynchronous result", func(t *testing.T) {
		values := completeTestMultipartValues()
		ctx := multipartActionContext(values)
		result := &testBlockingActionResult{
			started: make(chan struct{}),
			release: make(chan struct{}),
		}
		controller := &multipartResultController{result: result}
		invoker, _ := newMultipartActionInvoker(t, controller, policy.Create)
		task := invoker.InvokeAsync(ctx)
		select {
		case <-result.started:
		case <-time.After(2 * time.Second):
			t.Fatal("asynchronous result did not start")
		}
		if values.removeCalls.Load() != 0 {
			t.Fatalf("files were released before result completion: %d", values.removeCalls.Load())
		}
		close(result.release)
		task.Wait()
		if values.removeCalls.Load() != 1 {
			t.Fatalf("remove calls = %d, want 1", values.removeCalls.Load())
		}
	})
}

func completeTestMultipartValues() *testMultipartValues {
	file := newTestFormFile("upload.txt", "multipart-body")
	return newTestMultipartFormValues(
		url.Values{"title": {"multipart-title"}},
		map[string][]form.IFormFile{"upload": {file}},
	)
}

func multipartActionContext(values *testMultipartValues) *testContext {
	ctx := newTestContext(methods.POST, "/multipart")
	ctx.request.contentType = []string{MULTIPART_FORM_DATA}
	ctx.request.hasForm = true
	ctx.request.formValues = values
	return ctx
}

func newMultipartActionInvoker(
	t *testing.T,
	controller *multipartResultController,
	factory ParameterFactory,
) (*ActionInvoker, *ActionDescriptor) {
	t.Helper()
	descriptor := descriptorForAction(
		core.TypeOf[*multipartResultController](),
		methods.POST,
		(&multipartResultController{}).Upload,
	)
	invoker := &ActionInvoker{
		_descriptor: *descriptor,
		_method:     mustMethod(t, core.TypeOf[*multipartResultController](), descriptor.Name()),
		_factory:    factory,
		_activator:  &multipartResultActivator{controller: controller},
	}
	return invoker, descriptor
}

type multipartResultController struct {
	_context http.IHttpContext
	result   any
}

func (t *multipartResultController) HttpContext() core.Property[http.IHttpContext] {
	return core.PropertyFactory(func() http.IHttpContext { return t._context }, func(value http.IHttpContext) { t._context = value })
}

func (*multipartResultController) Authorize() (authorization.AuthorizeType, string) {
	return authorization.AllowAnonymous, ""
}

func (*multipartResultController) Cors() (string, bool) { return "", false }

func (t *multipartResultController) Upload(*multipartBindingPayload) any { return t.result }

type multipartResultActivator struct {
	controller *multipartResultController
}

func (t *multipartResultActivator) Create(http.IHttpContext, core.Type) any { return t.controller }

type testBlockingActionResult struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (*testBlockingActionResult) ExecuteResult(ActionContext) {}

func (t *testBlockingActionResult) ExecuteResultAsync(ActionContext) threading.Task {
	return threading.RunTask(func(...any) {
		t.once.Do(func() { close(t.started) })
		<-t.release
	}, nil)
}

type testMultipartValues struct {
	_fields     url.Values
	_files      map[string][]form.IFormFile
	removeCalls atomic.Int32
	_mu         sync.Mutex
	_closed     bool
	_lastError  error
}

var (
	_ form.IFormValues     = (*testMultipartValues)(nil)
	_ form.IFormFileValues = (*testMultipartValues)(nil)
)

func newTestMultipartFormValues(fields url.Values, files map[string][]form.IFormFile) *testMultipartValues {
	if fields == nil {
		fields = make(url.Values)
	}
	return &testMultipartValues{_fields: fields, _files: files}
}

func (*testMultipartValues) Parse() error { return nil }

func (t *testMultipartValues) LastError() error { return t._lastError }

func (t *testMultipartValues) Count() int { return len(t._fields) }

func (t *testMultipartValues) ContainsKey(key string) bool {
	_, ok := t._fields[key]
	return ok
}

func (t *testMultipartValues) TryGet(key string) ([]string, bool) {
	values, ok := t._fields[key]
	return append([]string(nil), values...), ok
}

func (t *testMultipartValues) Encode() string { return t._fields.Encode() }

func (t *testMultipartValues) Files() (form.IFormFileValues, error) { return t, nil }

func (t *testMultipartValues) GetFile(name string) (form.IFormFile, error) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._closed {
		return nil, errors.New("multipart form data has been removed")
	}
	files := t._files[name]
	if len(files) == 0 {
		return nil, errors.New("not found file: " + name)
	}
	return files[0], nil
}

func (t *testMultipartValues) GetFiles(name string) (collection.ReadonlyCollection[form.IFormFile], error) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._closed {
		return nil, errors.New("multipart form data has been removed")
	}
	files := t._files[name]
	if len(files) == 0 {
		return nil, errors.New("not found files: " + name)
	}
	list := &collection.List[form.IFormFile]{}
	list.AddRange(collection.AsEnumerable(files...))
	return list.AsReadOnly(), nil
}

func (t *testMultipartValues) RemoveAll() error {
	t._mu.Lock()
	defer t._mu.Unlock()
	if !t._closed {
		t._closed = true
		t.removeCalls.Add(1)
	}
	return nil
}

type testFormFile struct {
	name    string
	content string
}

func newTestFormFile(name, content string) *testFormFile {
	return &testFormFile{name: name, content: content}
}

func (t *testFormFile) File() multipart.File {
	return &testMemoryMultipartFile{Reader: bytes.NewReader([]byte(t.content))}
}

func (t *testFormFile) FileHeader() *multipart.FileHeader {
	return &multipart.FileHeader{Filename: t.name, Size: int64(len(t.content))}
}

func (*testFormFile) CompareTo(form.IFormFile) int { return 0 }
func (*testFormFile) GetHashCode() uint32          { return 0 }
func (t *testFormFile) ToString() string           { return t.name }

type testMemoryMultipartFile struct {
	*bytes.Reader
}

func (*testMemoryMultipartFile) Close() error { return nil }
