package internal

import (
	"net/url"
	"strings"
	"testing"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/routing"
)

type routeBinding struct {
	ID    int64  `json:"id" from:"route" required:"true"`
	Name  string `json:"name" from:"query"`
	Trace string `json:"trace"`
}

type routeJSONBinding struct {
	ID    int64  `json:"id" from:"route" required:"true"`
	Name  string `json:"name" required:"true"`
	Trace string `json:"trace" from:"query"`
}

type routeFormBinding struct {
	ID   int64  `json:"-" form:"id" from:"route" required:"true"`
	Name string `json:"name" required:"true"`
}

type routeNoJSONTagBinding struct {
	ID int64 `json:"-" from:"route" required:"true"`
}

type routeInvalidBinding struct {
	Values []string `json:"values" from:"route"`
}

type routeBindingController struct{}

func (*routeBindingController) Get(*routeBinding)                {}
func (*routeBindingController) JSON(*routeJSONBinding)           {}
func (*routeBindingController) Form(*routeFormBinding)           {}
func (*routeBindingController) NoJSONTag(*routeNoJSONTagBinding) {}
func (*routeBindingController) Invalid(*routeInvalidBinding)     {}

type testRouteValuesFeature struct {
	_values map[string]string
}

func (t *testRouteValuesFeature) RouteValues() core.Property[map[string]string] {
	return core.PropertyFactory(func() map[string]string {
		return t._values
	}, func(values map[string]string) {
		t._values = values
	})
}

func setTestRouteValues(ctx *testContext, values map[string]string) {
	feature := &testRouteValuesFeature{_values: values}
	ctx.features.Set(core.TypeOf[routing.IRouteValuesFeature](), feature)
}

func TestParameterPolicyBindsRouteValuesForQueryMethods(t *testing.T) {
	parameter := parameterFor(t, &routeBindingController{}, "Get")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.GET, "/orders/42")
	ctx.request.query = url.Values{"name": {"alice"}, "trace": {"trace-1"}, "id": {"99"}}
	setTestRouteValues(ctx, map[string]string{"id": "42"})

	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*routeBinding)
	if binding.ID != 42 || binding.Name != "alice" || binding.Trace != "trace-1" {
		t.Fatalf("route/query binding = %#v", binding)
	}

	ctx.request.query.Del("id")
	setTestRouteValues(ctx, map[string]string{"id": "not-an-int"})
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), `field "id"`) {
		t.Fatalf("invalid route value error = %v", err)
	}

	ctx.request.query.Set("id", "99")
	ctx.features.Set(core.TypeOf[routing.IRouteValuesFeature](), nil)
	ctx.request.query.Del("id")
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), `the field "id" is required`) {
		t.Fatalf("missing route value error = %v", err)
	}
}

func TestParameterPolicyDoesNotBindRouteFieldsFromQuery(t *testing.T) {
	parameter := parameterFor(t, &routeBindingController{}, "Get")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.GET, "/orders/42")
	ctx.request.query = url.Values{"id": {"99"}, "name": {"alice"}}
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), `the field "id" is required`) {
		t.Fatalf("query satisfied a route-only field: %v", err)
	}
}

func TestParameterPolicyBindsRouteAndJSONBody(t *testing.T) {
	parameter := parameterFor(t, &routeBindingController{}, "JSON")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/orders/42")
	ctx.request.contentType = []string{APPLICATION_JSON}
	ctx.request.body = &testBodyReader{data: []byte(`{"id":"not-an-integer","name":"alice"}`)}
	ctx.request.query = url.Values{"trace": {"trace-2"}}
	setTestRouteValues(ctx, map[string]string{"id": "42"})

	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*routeJSONBinding)
	if binding.ID != 42 || binding.Name != "alice" || binding.Trace != "trace-2" {
		t.Fatalf("route/JSON binding = %#v", binding)
	}

	ctx.request.body = &testBodyReader{data: []byte(`{"name":"alice"}`)}
	ctx.request.query.Del("trace")
	ctx.features.Set(core.TypeOf[routing.IRouteValuesFeature](), nil)
	if _, err := policy.Create(ctx, parameter); err == nil || !strings.Contains(err.Error(), `the field "id" is required`) {
		t.Fatalf("missing route value error = %v", err)
	}
}

func TestParameterPolicyBindsRouteAndFormBody(t *testing.T) {
	parameter := parameterFor(t, &routeBindingController{}, "Form")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.POST, "/orders/7")
	ctx.request.contentType = []string{APPLICATION_X_WWW_FORM_UNLENCODED}
	ctx.request.hasForm = true
	ctx.request.formValues = &form.Values{Forms: url.Values{"name": {"alice"}}}
	setTestRouteValues(ctx, map[string]string{"id": "7"})

	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*routeFormBinding)
	if binding.ID != 7 || binding.Name != "alice" {
		t.Fatalf("route/form binding = %#v", binding)
	}
}

func TestParameterPolicyBindsRouteFieldWithoutJSONName(t *testing.T) {
	parameter := parameterFor(t, &routeBindingController{}, "NoJSONTag")
	policy := core.New[*ParameterPolicy]()
	ctx := newTestContext(methods.GET, "/orders/9")
	ctx.request.query = url.Values{"id": {"99"}}
	setTestRouteValues(ctx, map[string]string{"id": "9"})

	value, err := policy.Create(ctx, parameter)
	if err != nil {
		t.Fatal(err)
	}
	binding := value.(*routeNoJSONTagBinding)
	if binding.ID != 9 {
		t.Fatalf("route binding = %#v, want ID 9", binding)
	}
}

func TestRouteBindingSourceValidation(t *testing.T) {
	descriptorForAction(core.TypeOf[*routeBindingController](), methods.GET, (&routeBindingController{}).Get)
	descriptorForAction(core.TypeOf[*routeBindingController](), methods.POST, (&routeBindingController{}).JSON)
	descriptorForAction(core.TypeOf[*routeBindingController](), methods.POST, (&routeBindingController{}).Form)
	assertPanicContains(t, "cannot be bound from route", func() {
		descriptorForAction(core.TypeOf[*routeBindingController](), methods.GET, (&routeBindingController{}).Invalid)
	})
}

func TestActionDescriptorLowerPreservesRoutePatternExpressions(t *testing.T) {
	descriptor := core.New[*ActionDescriptor](
		"/API",
		"/Orders/{ID:regex([A-Z]+)}",
		functionName((&routeBindingController{}).Get),
		"",
		methods.GET,
		core.TypeOf[*routeBindingController](),
		false,
		true,
		false,
	)
	if got := descriptor.Group(); got != "/api" {
		t.Fatalf("Group() = %q, want /api", got)
	}
	if got := descriptor.Path(); got != "/orders/{ID:regex([A-Z]+)}" {
		t.Fatalf("Path() = %q, want /orders/{ID:regex([A-Z]+)}", got)
	}
}

func TestDefaultEndpointRouteBuilderRegistersPatternRoutes(t *testing.T) {
	sources, routingProvider := newTestEndpointDataSource()
	app := &recordingApplicationBuilder{provider: newTestEndpointProvider(sources, routingProvider)}
	routeBuilder := core.New[*DefaultEndpointRouteBuilder](app)
	handlerFactory := func(factory AppFactory) http.RequestHandler {
		built := factory(func(_ http.IHttpContext, descriptor *ActionDescriptor) IActionInvoker {
			return &testActionInvoker{invoke: func(http.IHttpContext) threading.Task {
				return threading.CompletedTask()
			}}
		})
		return built.Build()
	}
	descriptor := descriptorForAction(core.TypeOf[*zeroParameterController](), methods.GET, (&zeroParameterController{}).Get)

	routeBuilder._map("/orders/{id:int}", handlerFactory, descriptor, methods.GET)
	endpoint, _, ok := sources.TryGetEndpoint(methods.GET, "/orders/42")
	if !ok || endpoint.DisplayName() != "/orders/{id:int}" {
		t.Fatalf("pattern endpoint = %v, %v", endpoint, ok)
	}
	routeBuilder._map("/orders/me", handlerFactory, descriptor, methods.GET)
	endpoint, _, ok = sources.TryGetEndpoint(methods.GET, "/orders/me")
	if !ok || endpoint.DisplayName() != "/orders/me" {
		t.Fatalf("static endpoint over pattern = %v, %v", endpoint, ok)
	}

	assertPanicContains(t, "conflicts with existing pattern", func() {
		routeBuilder._map("/orders/{name:int}", handlerFactory, descriptor, methods.GET)
	})
	assertPanicContains(t, "unknown route constraint", func() {
		routeBuilder._map("/orders/{id:unknown}", handlerFactory, descriptor, methods.GET)
	})
}
