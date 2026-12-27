// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"testing"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	absrouting "github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/core/threading"
)

type controllerFilterStub struct {
	calls int
}

func (t *controllerFilterStub) OnRouting(http.IHttpContext) threading.TaskAny[any] {
	t.calls++
	return threading.FromResult[any](nil)
}

type controllerFilterEndpointFactory struct {
	descriptor *ActionDescriptor
}

func (t *controllerFilterEndpointFactory) Create(route string, factory EndpointFactory, list collection.List[*ActionDescriptor]) {
	list.ForEach(func(_ int, descriptor *ActionDescriptor) {
		factory(joinRoutePath(route, "filtered"), func(AppFactory) http.RequestHandler {
			return func(http.IHttpContext) threading.Task { return threading.CompletedTask() }
		}, descriptor, descriptor.Method())
	})
}

type controllerFilterBuilderStub struct {
	descriptors collection.List[*ActionDescriptor]
}

func (t *controllerFilterBuilderStub) Build() collection.List[*ActionDescriptor] {
	return t.descriptors
}

func TestDefaultEndpointRouteBuilderBindsControllerFilters(t *testing.T) {
	sources, routingProvider := newTestEndpointDataSource()
	app := &recordingApplicationBuilder{provider: newTestEndpointProvider(sources, routingProvider)}
	descriptor := descriptorForAction(core.TypeOf[*zeroParameterController](), methods.GET, (&zeroParameterController{}).Get)
	provider := app.provider.(*fixedServiceProvider)
	provider.createInstance = func(serviceType core.Type, args ...any) any {
		return core.CreateInstance(serviceType, args...)
	}
	provider.services[core.TypeOf[IControllerActionEndpointFactory]().Guid()] = &controllerFilterEndpointFactory{descriptor: descriptor}
	provider.services[core.TypeOf[IControllerBuilder]().Guid()] = &controllerFilterBuilderStub{descriptors: collection.List[*ActionDescriptor]{descriptor}}

	builder := core.New[*DefaultEndpointRouteBuilder](app)
	prototype := &controllerFilterStub{}
	filterBuilder := builder.MapControllersRoute("/api").AddEndpointFilter(prototype)
	if filterBuilder == nil {
		t.Fatal("MapControllersRoute returned a nil filter builder")
	}

	endpoint, _, ok := sources.TryGetEndpoint(methods.GET, "/api/filtered")
	if !ok || endpoint == nil {
		t.Fatal("controller endpoint was not registered")
	}
	values := endpoint.Metadata().Get("__endpoint_filters")
	if len(values) != 1 {
		t.Fatalf("controller filter metadata = %#v, want one collection", values)
	}
	collection, ok := values[0].(interface {
		Filters() []absrouting.IEndpointFilter
	})
	if !ok || collection == nil {
		t.Fatalf("controller filter metadata[0] = %T, want filter collection", values[0])
	}
	filters := collection.Filters()
	if len(filters) != 1 {
		t.Fatalf("controller filters = %#v, want one filter", filters)
	}
	constructed, ok := filters[0].(*controllerFilterStub)
	if !ok || constructed == nil {
		t.Fatalf("controller filters[0] = %T, want *controllerFilterStub", filters[0])
	}
	if constructed == prototype {
		t.Fatal("AddEndpointFilter reused the prototype instance")
	}
}
