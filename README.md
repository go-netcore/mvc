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

**视图支持范围：`mvc` 模块仅支持单页应用（Single-Page Application，SPA）。**
`View` 和 `ViewWithData` 用于返回单个应用入口页，后续页面切换应由前端路由完成。
模块不提供多页站点所需的服务端页面组合、布局继承、partial、视图组件或视图缓存。
后续版本不保证增加或支持这些多页应用能力。

**实验性功能：`AddMvcWithView` 及其注册的内置 View 执行器。**
其 API 签名、视图发现与渲染行为以及相关依赖契约可能在不提供兼容保证的情况下变更或移除。
`AddMvc` 仍为稳定的控制器与 Web API 注册入口。结果类型和执行器的扩展契约属于模块内部实现，
当前不提供模块外注册或替换结果执行器的公开 API；需要视图渲染时使用 `AddMvcWithView`。

## 使用要求

- Go 1.21 或更高版本。
- `github.com/go-netcore/abs v1.0.9` 或兼容版本。
- `github.com/go-netcore/core v1.0.8` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.8` 或兼容版本。
- `github.com/go-netcore/logging v1.0.6` 或兼容版本。
- `github.com/go-netcore/routing v1.0.6` 或兼容版本。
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

	_ = services.BuildServiceProvider()
	fmt.Println("mvc services ready")
}
```

运行结果：

```text
mvc services ready
```

`AddMvc` 的第三个参数是服务集合；`lower=true` 表示对 `AddGroup`、Controller 路由名和
`WithUrl` 中的静态段生成小写路径，不改变 `MapControllersRoute` 前缀。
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
	}, false, app)
})
```

`enablelog` 只控制成功请求的 INFO 日志；失败和取消日志始终输出。生产环境通常传
`false`。

需要统一路径前缀时使用 `endpoints.MapControllersRoute("/api")`。`UseRouting` 必须位于
`UseEndpoints` 之前；MVC 对重复的 HTTP method/path 一律在配置期 panic，不使用 routing
默认 `Map*` 对静态路径“后注册覆盖”的语义。

## 控制器与路由

- Web API 控制器嵌入 `mvc.ControllerBase[T]`，页面控制器嵌入 `mvc.Controller[T]`。
- `Routing` 中使用 `AddGet`、`AddPost`、`AddPut`、`AddPatch`、`AddDelete` 注册默认
  `{controller}/{action}` 路由，或使用对应的 `WithUrl` 方法指定路径。
- `WithUrl` 支持 `routing` 模块的路由模式，例如 `{id}`、`{id?}`、`{id=1}`、`{*path}` 以及 `int`、`guid`、`minlength(n)`、`maxlength(n)`、`regex(expr)` 约束。
- `AddGroup` 为控制器增加统一前缀。所有方法均接受可选的 `allowAnonymous` 参数。
- 默认授权策略为 fail-closed；只有显式传入 `true` 或使用
  `authorization.AllowAnonymous` 的控制器才默认允许匿名访问。
- `Cors` 返回 `(policyName string, skip bool)`：`skip=true` 禁用该 Controller 的 CORS；否则非空策略名使用命名策略，空策略名继承管线 CORS 策略。
- `lower=true` 只将 `AddGroup`、Controller 路由名和 `WithUrl` 中的静态段转为小写；`MapControllersRoute` 前缀不做小写转换，参数段及其约束表达式保持原样。
- MVC 在拼接 `MapControllersRoute`、`AddGroup`、Controller 路由名和 `WithUrl` 时会先清理路径，连续 `/` 以及独立的 `.`、`..` 路径段会在模板解析前被折叠；使用 `..` 时应注意其可能跨越前一拼接段并改变最终路径。
- `ApiExplorerSettings(group, ignore)` 为当前 Controller 的全部 Action 设置 Swagger 文档分组和忽略标记：`ignore=true` 时排除该 Controller；多版本文档下 `group` 必须与 `SwaggerDoc.Version` 一致，单版本文档下空分组也会被收录；未调用时分组为空。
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

路由模式中的参数通过 `from:"route"` 绑定：

```go
func (c *HelloController) Routing(routes mvc.IControllerRouteBuilder) {
	routes.AddGetWithUrl("/orders/{id:int}", c.GetOrder, true)
}

type OrderParams struct {
	ID   int64  `json:"-" from:"route" required:"true"`
	Name string `json:"name" from:"query"`
}

func (*HelloController) GetOrder(params *OrderParams) any {
	return params
}
```

- GET、DELETE、OPTIONS、HEAD 从 query 和路由模式参数读取字段。
- POST、PUT、PATCH 根据 `Content-Type` 读取 JSON、URL-encoded form 或 multipart form，并可同时从路由模式参数读取字段。
- multipart form 参数可以是 `form.IFormFileValues`，也可以是单个结构体；结构体中的 `form.IFormFile`、`[]form.IFormFile` 和 `collection.ReadonlyCollection[form.IFormFile]` 字段按 `json`/`form` 标签名或字段名读取对应上传文件。文件字段使用 `from:"form"`（或省略来源），`application/x-www-form-urlencoded` 不能绑定文件字段。
- `from:"query"` 可强制单个字段从 query 读取，JSON body 中的同名字段不会覆盖它。
- `from:"route"` 强制单个字段只从匹配的路由参数读取；可与 `json:"-"` 同时使用，避免 JSON body 覆盖路由值。路由参数查找优先精确名称，其次使用唯一的忽略大小写匹配。
- `required:"true"` 对 query、form、JSON、route 字段及文件字段执行必填检查；非法或缺失参数返回 400。
- 仅导出字段参与绑定，未导出字段会被忽略。
- `from` 支持 `query`、`form`、`body`、`route`；GET、DELETE、OPTIONS、HEAD 不接受 `form` 和 `body`，会在路由配置阶段报错。
- 非文件字段的 query/form/route 绑定支持内置标量、自定义标量类型、标量指针和实现 `encoding.TextUnmarshaler` 的类型；来源可静态确定为 query/form/route 时，不支持的字段类型会在配置阶段报错。文件字段只能通过 POST、PUT、PATCH 的 multipart 请求绑定，GET、HEAD、DELETE、OPTIONS 或 `from:"query"`/`from:"route"` 文件字段会在配置阶段报错。默认 JSON 请求体继续由 `encoding/json` 解析，复杂类型不受影响。
- MVC 不额外设置请求体大小上限，由宿主服务器控制（例如 banality 的 `MaxRequestBodySize`）。
- 请求取消、读超时和超大请求分别归类为 499、408 和 413；无法分类的绑定失败返回 400。

## Action 结果

- 返回普通结构体、基础类型或 `any` 时序列化为 JSON。
- 返回由 `ControllerBase.JsonResult`、`Controller.View` 或 `Controller.ViewWithData` 创建的
  `mvc.IActionResult` 时，执行对应内置结果。
- 返回 `error` 时，`nil` 表示空 200，非 `nil` 记录日志并返回 500 JSON。
- 结果写入传播请求取消 token；响应已经开始时不会追加第二个错误响应。
- 结果类型和执行器的扩展契约属于模块内部实现，当前不提供模块外注册或替换执行器的公开 API。

`View` 和 `ViewWithData` 从内容根目录的 `views/<ControllerName>/<ViewName>.html` 查找
`html/template` 模板：优先使用 Controller 和 View 的原始大小写，未找到时回退到全小写路径。
缺少模板返回 404，路径穿越或非法视图名返回 400，模板执行失败返回 500。
View 执行要求请求 scope 中存在已注册的内部 View 执行器：`AddMvcWithView`（实验性）
使用 `TryAdd` 注册内置 View 执行器，`AddMvc` 不注册；仅使用 `AddMvc` 时执行视图结果返回
500（`view executor is not registered`）。

## 生命周期与并发

控制器优先从请求 scope 解析；MVC 自行创建的控制器在结果任务结束后释放，scope 管理的实例
不会重复释放。配置期构建控制器和路由，运行期 Action 调用按请求隔离，不要把 HTTP 上下文或
请求级结果对象保存到请求结束后继续使用。

MVC 会在 Action 及其结果任务完成后对已解析的 multipart 表单调用 `RemoveAll`，关闭文件句柄并
释放临时文件。Action 可在执行期间读取 `IFormFile`，但不得把文件引用保留到请求结束之后；业务
代码仍可提前调用 `RemoveAll`，该操作可重复执行。

`AddMvcWithView`（实验性）在 `AddMvc` 基础上注册内置 View executor；两者只能选择其一。控制器注册
必须发生在构建服务提供器和启动宿主之前。

MVC 端点注册只能在配置期、宿主触发 `ApplicationStarted` 之前完成。正常宿主应在
`Startup.Configure` 的 `UseEndpoints` 回调中调用 `MapControllers` 或
`MapControllersRoute`，不支持在启动后注册端点。按当前实现，启动后注册模式端点会因
`IRoutePatternCollection.Add` 返回错误而 panic；纯静态端点不会 fail-fast，而是写入
`Endpoints()` 返回的临时快照，不会加入活动路由表，也不应依赖该行为。

## 当前限制

- 仅支持单页应用；不提供多页站点、布局继承、partial、视图组件或视图缓存，后续版本不保证支持。
- 不提供过滤器、模型验证规则、内容协商、API 版本管理或自动扫描/注册控制器。
- 不实现认证、授权和 CORS 算法；这些能力由 `security`、`cors` 等模块提供。
- 每次 View 执行都会重新解析模板，不提供视图缓存、热重载或自定义模板引擎。
- 不提供模块外注册或替换结果执行器的公开 API。
- `AddMvcWithView` 与内置 View 执行器为实验性功能，其 API、视图发现和渲染契约可能发生不兼容调整。
- 不提供 Swagger/OpenAPI 输出；使用 `swago` 生成文档。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/mvc)
- [指南](https://doc.go-netcore.net/cn/mvc)
- [源码仓库](https://github.com/go-netcore/mvc)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
