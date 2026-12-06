// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"bytes"
	"errors"
	"html/template"
	"os"
	"path/filepath"
	"strings"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core/threading"
)

const __html_content = "text/html"

var errViewEscapesRoot = errors.New("view path escapes the views directory")

type ViewResultExecutor struct {
	_defaultContentType string
}

func (t *ViewResultExecutor) Ctor() {
	t._defaultContentType = __html_content
}

func (t *ViewResultExecutor) ExecuteAsync(context ActionContext, result *ViewResult) threading.Task {
	ctx := context.HttpContext().Get()
	if ctx == nil || ctx.Response() == nil {
		return threading.CompletedTask()
	}
	if result == nil {
		return writeViewError(ctx, 500, "view result is nil")
	}
	descriptor := context.ActionDescriptor().Get()
	if descriptor == nil {
		return writeViewError(ctx, 500, "action descriptor is not available")
	}
	static := features.Get[features.IHttpStaticFileFeature](ctx.Features())
	if static == nil {
		return writeViewError(ctx, 500, "static file feature is not available")
	}
	root := strings.TrimSpace(static.ContentRootPath())
	if root == "" {
		return writeViewError(ctx, 500, "content root path is not configured")
	}

	page := result._view
	if strings.TrimSpace(page) == "" {
		page = descriptor.Name()
	}
	name, err := resolveViewPath(root, descriptor.DisplayName(), page)
	if err != nil {
		return writeViewError(ctx, 400, "invalid view path")
	}
	name, err = resolveExistingViewPath(root, name)
	if err != nil {
		if errors.Is(err, errViewEscapesRoot) {
			return writeViewError(ctx, 400, "invalid view path")
		}
		if errors.Is(err, os.ErrNotExist) {
			return writeViewError(ctx, 404, "view not found")
		}
		return writeViewError(ctx, 500, "view is not accessible")
	}
	tmpl, err := template.ParseFiles(name)
	if err != nil {
		return writeViewError(ctx, 500, "view template is invalid")
	}
	buffer := bytes.NewBuffer(nil)
	if err := tmpl.Execute(buffer, result._data); err != nil {
		return writeViewError(ctx, 500, "view rendering failed")
	}

	response := ctx.Response()
	if !response.HasStarted() {
		statusCode := result._statusCode
		if statusCode <= 0 {
			statusCode = 200
		}
		response.StatusCode().Set(statusCode)
	}
	contentType := result._contentType
	if contentType == "" {
		contentType = t._defaultContentType
	}
	if contentType == "" {
		contentType = __html_content
	}
	return response.WriteAsync(buffer.String(), contentType, "utf-8", requestCancellationToken(ctx))
}

func resolveViewPath(root, folder, page string) (string, error) {
	page = strings.TrimSpace(strings.ToLower(page))
	if page == "" || filepath.IsAbs(page) || filepath.VolumeName(page) != "" {
		return "", errors.New("invalid view name")
	}
	if !strings.HasSuffix(page, ".html") {
		page += ".html"
	}
	viewsRoot := filepath.Join(root, "views")
	name := filepath.Join(viewsRoot, strings.ToLower(folder), filepath.FromSlash(page))
	relative, err := filepath.Rel(viewsRoot, name)
	if err != nil {
		return "", err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) || filepath.IsAbs(relative) {
		return "", errViewEscapesRoot
	}
	return name, nil
}

func resolveExistingViewPath(root, name string) (string, error) {
	viewsRoot := filepath.Join(root, "views")
	realRoot, err := filepath.EvalSymlinks(viewsRoot)
	if err != nil {
		return "", err
	}
	realName, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(realRoot, realName)
	if err != nil {
		return "", err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) || filepath.IsAbs(relative) {
		return "", errViewEscapesRoot
	}
	info, err := os.Stat(realName)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("view path must reference a file")
	}
	return realName, nil
}

func writeViewError(ctx http.IHttpContext, statusCode int, message string) threading.Task {
	response := ctx.Response()
	if response.HasStarted() {
		return response.CompleteAsync()
	}
	response.StatusCode().Set(statusCode)
	return response.WriteAsync(message, "text/plain; charset=utf-8", "utf-8", requestCancellationToken(ctx))
}
