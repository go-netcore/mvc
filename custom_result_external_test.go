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
)

type externalResult struct{}

func (*externalResult) ExecuteResult(mvc.ActionContext) {}
func (*externalResult) ExecuteResultAsync(ctx mvc.ActionContext) threading.Task {
	return ctx.HttpContext().Get().Response().CompleteAsync()
}

type externalResultExecutor struct{}

func (*externalResultExecutor) ExecuteAsync(ctx mvc.ActionContext, result *externalResult) threading.Task {
	return result.ExecuteResultAsync(ctx)
}

var _ mvc.IActionResult = (*externalResult)(nil)
var _ mvc.IActionResultExecutor[*externalResult] = (*externalResultExecutor)(nil)

type overrideJsonExecutor struct{}

func (*overrideJsonExecutor) ExecuteAsync(ctx mvc.ActionContext, result *mvc.JsonResult) threading.Task {
	return ctx.HttpContext().Get().Response().WriteAsync("custom-executor", "text/plain", "utf-8", ctx.HttpContext().Get().RequestAborted().Get())
}

func TestRequestServicesExecutorOverrideIsUsed(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvc(func(mvc.IControllerBuilder) {}, false, services)
	ginject.AddSingleton[mvc.IActionResultExecutor[*mvc.JsonResult], *overrideJsonExecutor](services)
	provider := services.BuildServiceProvider(nil)
	if provider == nil {
		t.Fatal("service provider is nil")
	}
	ctx := &executorContext{services: provider, response: &executorResponse{status: 200}}
	result := core.New[*mvc.JsonResult]("ignored")
	result.ExecuteResultAsync(mvc.NewActionContext(ctx, nil)).Wait()
	if ctx.response.body != "custom-executor" {
		t.Fatalf("response body = %q, want custom executor output", ctx.response.body)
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
