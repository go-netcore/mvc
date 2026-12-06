// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

// Package mvc implements the components to support Model-View-Controller pattern.
//
// It's the one of the core extensions of the framework, supported by dependency
// injection and implemented components based on 'github.com/go-netcore/routing'.
//
//
// Built-in tow abstract classes, ControllerBase and Controller as the base class
// for controllers, unified use of JSON format for serialization/deserialization.
// All controllers that implement IControllerBase must inherit one of two base
// classes, for example:
//
// # How to implement a controller for Web API
//
// Inherit ControllerBase and implementing Web API actions:
//
//		// define the parameter for receive
//		type SomeP struct {
//		    // the tag 'from' represents the field value read location, default is body
//		    // the tag 'required' represents the field whether it is mandatory or not
//		    Id       int64    `json:"id" from:"query"'
//
//		    // the tag 'required' represents the field whether it is mandatory or not,
//		    // automatic response a error message when the request not include the value of this field
//		    // default is false
//		    UserName string   `json:"userName" required:"true"`
//		    Password string   `json:"password" required:"true"`
//		}
//
//		// define the api controller
//		type UserController struct {
//		    mvc.ControllerBase[*UserController]          # inherit Base-Class
//		}
//
//		// override 'Authorize' to configure authorization options
//		func (t *UserController) Authorize() (authorization.AuthorizeType, string) {
//		    return authorization.Default, "policy_name"  # Authorization scheme and policy
//		}
//
//		// override 'Cors' to configure Cross-Origin Resource Sharing options
//		func (t *UserController) Authorize() string {
//		    return "some_policy"
//		}
//
//		// implement 'Routing' action to configure HTTP routes
//		func (t *UserController) Routing(builder mvc.IControllerRouteBuilder) {
//		    // configure the group for current controller, optional, route: /pc/user/~
//		    builder.AddGroup("/pc")
//
//		    // configure 'Get' method as HTTP GET and use the default route, route: /pc/user/get
//		    // the second parameter represents whether anonymous access is allowed or not
//		    builder.AddGet(t.Get, true)
//
//		    // configure 'Insert' method as HTTP POST and use the default route, route: /pc/user/insert
//		    builder.AddPost(t.Insert)
//
//		    // configure 'Modify' method as HTTP PUT and use the custom route, route: /pc/user/update
//		    builder.AddPutWithUrl("/update", t.Modify)
//		}
//
//		// the action of Web API, example for normal struct as returns
//		func(c *UserController) Get(p *SomeP) SomeR {
//		    // using specific struct as return value
//		    return SomeR{}
//		}
//
//		// action of Web API, example for unified interface
//		func(c *UserController) Insert(p *SomeP) mvc.IActionResult {
//		    // use an instance that implements the 'IActionResult' interface as the return value
//		    return t.JsonResult(struct{}{})
//		}
//
//		// action of Web-API, example for generic type as returns
//		func(c *UserController) Modify(p *SomeP) any {
//		    // use anonymous type instance as the return value
//		    return struct{}{}
//		}
//
//		// action of Web-API, example for no return value
//		func(c *UserController) Refresh(p *SomeP) {
//		    t.HttpContext().Response().Get().WriteAsync("some_content", "application/json", "utf-8", nil)
//		}
//
// # How to implement a controller for page-view
//
// Inherit Controller and implementing page-view actions:
//
//		// define the page-view controller
//		type HomeController struct {
//		    mvc.Controller[*HomeController]              # inherit Base-Class
//		}
//
//		// omitting authorization and CORS configuration
//		// ...
//
//		// configure HTTP route
//		func (t *HomeController) Routing(builder mvc.IControllerRouteBuilder) {
//		    // configure 'Get' method as HTTP GET and use the default route, route: /home/index
//		    // the page-view action must be HTTP GET
//		    builder.AddGet(t.Index, true)
//		}
//
//		// the route for this action is '/home/index.html'
//		func(c *HomeController) Index() mvc.IActionResult {
//		    // use the action name 'Index' as the basis for finding the page file
//		    return t.View()
//		}
//
//		// the route for this action is '/home/detail.html'
//		func(c *HomeController) Detail() mvc.IActionResult {
//		    // use the parameter of 'about' as the basis for finding the page file(about.html)
//		    return t.View("about")
//		}
//
// # According to the above example code, the project structure must be as follows
//
//  project/
//  ├── main.go
//  ├── app.json
//  ├── app.dev.json
//  ├── controller/                  # the location of the controller files is optional
//  │      ├── user.controller.go    # implementation code of Web api controller
//  │      └── home.controller.go    # implementation code of page-view controller
//  └── views/                       # the location of the page file must be a folder named 'views' in the root directory
//         └── home/                 # the folder name must be the same as the named of the controller name prefix
//                ├── index.html     # corresponding to 'Index' method of HomeController
//                └── about.html     # corresponding to 'Detail' method of HomeController(because the action View("about"))
//
// # Add required components
//
// Add MVC services to the dependency injection container using the
// static method AddMvc, AddMvcWithView, UseRouting and UseEndpoints,
// as necessary middleware, must be configured into the HTTP pipeline.
// Continue using the previous example:
//
// 1. AddMvc register the necessary components to the DI container for Web-API.
//		AddMvc(func(builder mvc.IControllerBuilder) {
//		    builder.AddController(&controller.UserController{})
//			// if register the view controller, throw exception in runtime
//		    builder.AddController(&controller.HomeController{})
//		}, true, services)
// 2. AddMvcWithView has added support for page-view on the basis of AddMvc.
//
//		AddMvcWithView(func(builder mvc.IControllerBuilder) {
//		    builder.AddController(&controller.UserController{})
//		    builder.AddController(&controller.HomeController{})
//		}, true, services)
//
// # !!!CAUTION!!!
//
// Be sure to use only one of AddMvc and AddMvcWithView, otherwise errors are unpredictable!
//
// # Middleware for MVC
//
// UseRouting and UseEndpoints register required middleware to HTTP
// pipeline for MVC:
//
//		// must register before UseEndpoints
//		UseRouting(app)
//
//		// map controllers to endpoints with default routing pattern
//		UseEndpoints(func(endpoints IEndpointRouteBuilder) {
//		    // default configure
//		    endpoints.MapControllers()
//
//		    // when a unified path prefix needs to be configured
//		    // endpoints.MapControllersRoute("/api")
//		}, app)
//
// Visit https://github.com/go-netcore/example.git repository for details.
//
// # Core Object
//
// ControllerBase,
// Controller,
// AddMvc,
// AddMvcWithView,
// UseRouting,
// UseEndpoints
//
// # Guide
//
// https://github.com/go-netcore/example.git
//
// https://doc.go-netcore.net/ext/mvc
package mvc
//  @ Create by 18lii 2023-1-19