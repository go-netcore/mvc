# GO-NETCORE MVC

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/mvc.svg)](https://pkg.go.dev/github.com/go-netcore/mvc)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/mvc.svg?style=flat-square)](https://github.com/go-netcore/mvc/tags)

<div align="left">

中文 | [English](README_EN.md)

</div>

`mvc` 为 GO-NETCORE 提供 Controller/Action、显式路由注册、参数绑定、JSON/View 结果和
路由端点集成。控制器通过 `IControllerBase` 接入，使用 `ControllerBase[T]` 编写 Web API，
使用 `Controller[T]` 编写页面视图。

本模块依赖 `routing` 完成端点匹配，依赖 `http` 提供请求上下文和响应能力，不负责监听端口、
HTTP 协议解析、身份认证实现或视图模板发现。

## 使用要求

- Go 1.21 或更高版本。
- `github.com/go-netcore/abs v1.0.2` 或兼容版本。
- `github.com/go-netcore/core v1.0.2` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.1` 或兼容版本。
- `github.com/go-netcore/routing v1.0.1` 或兼容版本。
- 运行时需要 `ghost`、`banality`、`http` 或自定义宿主提供 HTTP 管线。

## 安装

```bash
go get github.com/go-netcore/mvc@latest
```

## 快速开始

下面的程序定义一个匿名访问的 `HelloController`，把控制器注册到 MVC 服务并构建依赖注入容器：

```go
package main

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

func main() {
	services := core.New[*ginject.ServiceCollection]()
	mvc.AddMvc(func(builder mvc.IControllerBuilder) {
		builder.AddController(&HelloController{})
	}, true, services)

	_ = services.BuildServiceProvider(nil)
	fmt.Println("mvc services ready")
}
```

运行结果：

```text
mvc services ready
```

`AddMvc` 的第三个参数是服务集合；`lower=true` 表示生成的 Controller/Action 路径使用小写。
快速开始只验证 MVC 注册，实际请求需要由 Web 宿主启动 HTTP 管线。

## 宿主接入

使用 `ghost` 时，在服务配置中注册 MVC，并在 HTTP 管线中先调用 `UseRouting`，再调用
`UseEndpoints`：

```go
builder.ConfigureServices(func(_ ghost.IWebHostBuilderContext, services ginject.IServiceCollection) {
	mvc.AddMvc(func(builder mvc.IControllerBuilder) {
		builder.AddController(&HelloController{})
	}, true, services)
})

builder.Configure(func(app http.IApplicationBuilder, _ ghost.IWebHostBuilderContext) {
	mvc.UseRouting(app)
	mvc.UseEndpoints(func(endpoints mvc.IEndpointRouteBuilder) {
		endpoints.MapControllers()
	}, app)
})
```

需要统一路径前缀时使用 `endpoints.MapControllersRoute("/api")`。`UseRouting` 必须位于
`UseEndpoints` 之前；重复的 HTTP method/path 会在配置期被拒绝。

## 控制器与路由

- Web API 控制器嵌入 `mvc.ControllerBase[T]`，页面控制器嵌入 `mvc.Controller[T]`。
- `Routing` 中使用 `AddGet`、`AddPost`、`AddPut`、`AddPatch`、`AddDelete` 注册默认
  `{controller}/{action}` 路由，或使用对应的 `WithUrl` 方法指定路径。
- `AddGroup` 为控制器增加统一前缀。所有方法均接受可选的 `allowAnonymous` 参数。
- 默认授权策略为 fail-closed；只有显式传入 `true` 或使用
  `authorization.AllowAnonymous` 的控制器才默认允许匿名访问。
- `Cors` 返回 CORS 策略名，由 `cors` 和 `security` 模块执行。
- 路由描述符和 Action 注册顺序稳定，便于诊断和生成 API 文档。

## 参数绑定

Action 的结构体参数通过 `json`、`from` 和 `required` 标签绑定：

```go
type UserQuery struct {
	ID   int64  `json:"id" from:"query" required:"true"`
	Name string `json:"name" required:"true"`
}

func (*HelloController) Find(query *UserQuery) any {
	return query
}
```

- GET、DELETE、OPTIONS、HEAD 从 query 读取参数。
- POST、PUT、PATCH 根据 `Content-Type` 读取 JSON、URL-encoded form 或 multipart form。
- `from:"query"` 可强制单个字段从 query 读取，JSON body 中的同名字段不会覆盖它。
- `required:"true"` 对 query、form 和 JSON 字段执行必填检查；非法或缺失参数返回 400。
- 请求体默认上限为 28 MiB，可通过 `builder.SetMaxRequestBodySize(size)` 调整。
- 请求取消、读超时和超大请求分别归类为 499、408 和 413；无法分类的绑定失败返回 400。

## Action 结果

- 返回普通结构体、基础类型或 `any` 时序列化为 JSON。
- 返回 `mvc.IActionResult` 时执行对应结果，包括内置 `JsonResult` 和 `ViewResult`。
- 返回 `error` 时，`nil` 表示空 200，非 `nil` 记录日志并返回 500 JSON。
- 结果写入传播请求取消 token；响应已经开始时不会追加第二个错误响应。
- 模块外可实现 `IActionResult`，并通过请求 scope 注册
  `IActionResultExecutor[T]` 覆盖内置结果执行器。

`View` 和 `ViewWithData` 从内容根目录的 `views/<controller>/<view>.html` 查找
`html/template` 模板。缺少模板返回 404，路径穿越或非法视图名返回 400，模板执行失败返回 500。

## 生命周期与并发

控制器优先从请求 scope 解析；MVC 自行创建的控制器在结果任务结束后释放，scope 管理的实例
不会重复释放。配置期构建控制器和路由，运行期 Action 调用按请求隔离，不要把 `ActionContext`、
HTTP 上下文或请求级结果对象保存到请求结束后继续使用。

`AddMvc` 与 `AddMvcWithView` 只能选择其一。控制器注册必须发生在构建服务提供器和启动宿主之前。

## 当前限制

- 不提供过滤器、模型验证规则、内容协商、API 版本管理或自动扫描/注册控制器。
- 不实现认证、授权和 CORS 算法；这些能力由 `security`、`cors` 等模块提供。
- 每次 View 执行都会重新解析模板，不提供视图缓存、热重载或自定义模板引擎。
- 不提供 Swagger/OpenAPI 输出；使用 `swago` 生成文档。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/mvc)
- [指南](https://doc.go-netcore.net/cn/mvc)
- [源码仓库](https://github.com/go-netcore/mvc)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
