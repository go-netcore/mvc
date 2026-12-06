package mvc

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/ginject"
)

type ExampleController struct {
	Controller[*ExampleController]
}

func (t *ExampleController) Routing(builder IControllerRouteBuilder) {

}

var services ginject.IServiceCollection

var app http.IApplicationBuilder

func ExampleAddMvc() {
	AddMvc(func(builder IControllerBuilder) {
		// register you controller, must be implementation of IControllerBase
		builder.AddController(&ExampleController{})
	}, true, services)
}

func ExampleUseRouting() {
	UseRouting(app)
}

func ExampleUseEndpoints() {
	// map controllers to endpoints with default routing pattern
	UseEndpoints(func(endpoints IEndpointRouteBuilder) {
		endpoints.MapControllers()
	}, app)
	// map controllers to endpoints with prefix
	UseEndpoints(func(endpoints IEndpointRouteBuilder) {
		endpoints.MapControllersRoute("/api")
	}, app)
}