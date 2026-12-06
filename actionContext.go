// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/mvc/internal"
)

// ActionContext 是 Action 结果执行为模块外代码提供的稳定公开名称。
type ActionContext = internal.ActionContext

// JsonResult 公开内置 JSON 结果类型，便于注册或覆盖对应 executor。
type JsonResult = internal.JsonResult

// ViewResult 公开内置 View 结果类型，便于注册或覆盖对应 executor。
type ViewResult = internal.ViewResult

// NewActionContext 创建自定义 IActionResult 所需的 ActionContext。
func NewActionContext(context http.IHttpContext, descriptor *ActionDescriptor) ActionContext {
	return internal.NewActionContext(context, descriptor)
}
