package mvc_test

import (
	"fmt"

	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/mvc"
)

type HelloController struct {
	mvc.ControllerBase[*HelloController]
}

func (c *HelloController) Routing(routes mvc.IControllerRouteBuilder) {
	routes.AddGet(c.Hello, true)
}

func (*HelloController) Hello() string {
	return "hello"
}

func ExampleAddMvc() {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvc(func(builder mvc.IControllerBuilder) {
		builder.AddController(&HelloController{})
	}, true, services)

	_ = services.BuildServiceProvider(nil)
	fmt.Println("mvc services ready")

	// Output:
	// mvc services ready
}
