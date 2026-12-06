// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"bytes"
	"html/template"
	"strings"
)
import (
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/header"
	"github.com/go-netcore/core/threading"
)

const __html_content = "text/html"

type ViewResultExecutor struct {
	_defaultContentType string
}

func (t *ViewResultExecutor) Ctor() {
	t._defaultContentType = "text/html"
}

func (t *ViewResultExecutor) ExecuteAsync(context ActionContext, result *ViewResult) threading.Task {
	response := context.HttpContext().Get().Response()
	var r, folder, page string
	folder = context.ActionDescriptor().Get().DisplayName()
	if result._view == "" || strings.TrimSpace(result._view) == "" {
		page = context.ActionDescriptor().Get().Name()
	} else {
		page = result._view
	}
	static := features.Get[features.IHttpStaticFileFeature](context.HttpContext().Get().Features())
	root := static.ContentRootPath()
	name := root + "/" + "views/" + strings.ToLower(folder) + "/" + strings.ToLower(page) + ".html"

	if tmpl, err := template.ParseFiles(name); err == nil {
		buffer := bytes.NewBuffer(make([]byte, 0))
		if err := tmpl.Execute(buffer, result._data); err == nil {
			r = buffer.String()
		} else {
			result._statusCode = 404
		}
	}
	//if file, err := os.ReadFile(name); err == nil {
	//	r = string(file)
	//} else {
	//	result._statusCode = 404
	//}

	response.StatusCode().Set(result._statusCode)
	response.Headers().Set(header.ContentType, result._contentType)
	return response.WriteAsync(r, result._contentType, "utf-8", nil)
}
