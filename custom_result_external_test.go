// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc_test

import (
	"testing"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/mvc"
	"github.com/go-netcore/mvc/internal"
)

type externalResult struct{}

func (*externalResult) ExecuteResult(internal.ActionContext) {}
func (*externalResult) ExecuteResultAsync(ctx internal.ActionContext) threading.Task {
	return ctx.HttpContext().Get().Response().CompleteAsync()
}

type externalResultExecutor struct{}

func (*externalResultExecutor) ExecuteAsync(ctx internal.ActionContext, result *externalResult) threading.Task {
	return result.ExecuteResultAsync(ctx)
}

var _ mvc.IActionResult = (*externalResult)(nil)
var _ internal.IActionResultExecutor[*externalResult] = (*externalResultExecutor)(nil)

type overrideJsonExecutor struct{}

func (*overrideJsonExecutor) ExecuteAsync(ctx internal.ActionContext, result *internal.JsonResult) threading.Task {
	return ctx.HttpContext().Get().Response().WriteAsync("custom-executor", "text/plain", "utf-8", ctx.HttpContext().Get().RequestAborted().Get())
}

type overrideViewExecutor struct{}

func (*overrideViewExecutor) ExecuteAsync(ctx internal.ActionContext, result *internal.ViewResult) threading.Task {
	return ctx.HttpContext().Get().Response().WriteAsync("custom-view-executor", "text/plain", "utf-8", ctx.HttpContext().Get().RequestAborted().Get())
}

var _ internal.IActionResultExecutor[*internal.ViewResult] = (*overrideViewExecutor)(nil)

func TestRequestServicesExecutorOverrideIsUsed(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvc(func(mvc.IControllerBuilder) {}, false, services)
	services.Replace(
		core.TypeOf[internal.IActionResultExecutor[*internal.JsonResult]](),
		core.TypeOf[*overrideJsonExecutor](),
		ginject.Singleton,
	)
	provider := services.BuildServiceProvider()
	if provider == nil {
		t.Fatal("service provider is nil")
	}
	ctx := &executorContext{services: provider, response: &executorResponse{status: 200}}
	result := core.New[*internal.JsonResult]("ignored")
	result.ExecuteResultAsync(internal.NewActionContext(ctx, nil)).Wait()
	if ctx.response.body != "custom-executor" {
		t.Fatalf("response body = %q, want custom executor output", ctx.response.body)
	}
}

func TestAddMvcViewExecutionRequiresRegisteredExecutor(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvc(func(mvc.IControllerBuilder) {}, false, services)
	provider := services.BuildServiceProvider()
	ctx := &executorContext{services: provider, response: &executorResponse{status: 200}}
	result := core.New[*internal.ViewResult]()
	result.ExecuteResultAsync(internal.NewActionContext(ctx, nil)).Wait()
	if ctx.response.status != 500 || ctx.response.body != "view executor is not registered" {
		t.Fatalf("response = %d %q, want 500 view executor is not registered", ctx.response.status, ctx.response.body)
	}
}

func TestAddMvcAllowsCustomViewExecutor(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvc(func(mvc.IControllerBuilder) {}, false, services)
	ginject.AddSingleton[internal.IActionResultExecutor[*internal.ViewResult], *overrideViewExecutor](services)
	provider := services.BuildServiceProvider()
	ctx := &executorContext{services: provider, response: &executorResponse{status: 200}}
	result := core.New[*internal.ViewResult]()
	result.ExecuteResultAsync(internal.NewActionContext(ctx, nil)).Wait()
	if ctx.response.body != "custom-view-executor" {
		t.Fatalf("response body = %q, want custom view executor output", ctx.response.body)
	}
}

func TestAddMvcWithViewPreservesCustomViewExecutor(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	ginject.AddSingleton[internal.IActionResultExecutor[*internal.ViewResult], *overrideViewExecutor](services)
	mvc.AddMvcWithView(func(mvc.IControllerBuilder) {}, false, services)
	provider := services.BuildServiceProvider()
	ctx := &executorContext{services: provider, response: &executorResponse{status: 200}}
	result := core.New[*internal.ViewResult]()
	result.ExecuteResultAsync(internal.NewActionContext(ctx, nil)).Wait()
	if ctx.response.body != "custom-view-executor" {
		t.Fatalf("response body = %q, want preserved custom view executor output", ctx.response.body)
	}
}

func TestAddMvcWithViewSupportsReplacedViewExecutor(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvcWithView(func(mvc.IControllerBuilder) {}, false, services)
	services.Replace(
		core.TypeOf[internal.IActionResultExecutor[*internal.ViewResult]](),
		core.TypeOf[*overrideViewExecutor](),
		ginject.Singleton,
	)
	provider := services.BuildServiceProvider()
	ctx := &executorContext{services: provider, response: &executorResponse{status: 200}}
	result := core.New[*internal.ViewResult]()
	result.ExecuteResultAsync(internal.NewActionContext(ctx, nil)).Wait()
	if ctx.response.body != "custom-view-executor" {
		t.Fatalf("response body = %q, want replaced view executor output", ctx.response.body)
	}
}

type executorContext struct {
	http.IHttpContext
	services core.IServiceProvider
	response *executorResponse
	token    *threading.CancellationToken
}

func (t *executorContext) Response() http.IHttpResponse { return t.response }
func (t *executorContext) RequestServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider { return t.services }, func(value core.IServiceProvider) { t.services = value })
}
func (t *executorContext) RequestAborted() core.Property[*threading.CancellationToken] {
	return core.PropertyFactory(func() *threading.CancellationToken { return t.token }, func(value *threading.CancellationToken) { t.token = value })
}

type executorResponse struct {
	http.IHttpResponse
	status  int
	body    string
	started bool
}

func (t *executorResponse) StatusCode() core.Property[int] {
	return core.PropertyFactory(func() int { return t.status }, func(value int) { t.status = value })
}
func (t *executorResponse) HasStarted() bool { return t.started }
func (t *executorResponse) WriteAsync(content, _, _ string, _ *threading.CancellationToken) threading.Task {
	t.body = content
	t.started = true
	return threading.CompletedTask()
}
func (t *executorResponse) CompleteAsync() threading.Task {
	t.started = true
	return threading.CompletedTask()
}
