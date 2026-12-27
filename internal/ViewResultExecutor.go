// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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
	ctx := context._httpContext
	if ctx == nil || ctx.Response() == nil {
		return threading.CompletedTask()
	}
	if result == nil {
		return writeViewError(ctx, 500, "view result is nil")
	}
	descriptor := context._descriptor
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
	paths, err := resolveViewPaths(root, descriptor.DisplayName(), page)
	if err != nil {
		return writeViewError(ctx, 400, "invalid view path")
	}
	name, err := resolveFirstExistingViewPath(root, paths)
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
	if response.HasStarted() {
		return response.CompleteAsync()
	}
	if result._statusCode > 0 {
		response.StatusCode().Set(result._statusCode)
	} else if response.StatusCode().Get() <= 0 {
		response.StatusCode().Set(200)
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

// resolveViewPaths 返回视图候选路径：原始大小写优先，缺失时回退到全小写路径。
func resolveViewPaths(root, folder, page string) ([]string, error) {
	page = strings.TrimSpace(page)
	if page == "" || filepath.IsAbs(page) || filepath.VolumeName(page) != "" {
		return nil, errors.New("invalid view name")
	}
	if !strings.EqualFold(filepath.Ext(page), ".html") {
		page += ".html"
	}
	viewsRoot := filepath.Join(root, "views")
	paths := make([]string, 0, 2)
	add := func(folder, page string) error {
		name := filepath.Join(viewsRoot, folder, filepath.FromSlash(page))
		relative, err := filepath.Rel(viewsRoot, name)
		if err != nil {
			return err
		}
		if relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) || filepath.IsAbs(relative) {
			return errViewEscapesRoot
		}
		paths = append(paths, name)
		return nil
	}
	if err := add(folder, page); err != nil {
		return nil, err
	}
	lowerFolder := strings.ToLower(folder)
	lowerPage := strings.ToLower(page)
	if lowerFolder != folder || lowerPage != page {
		if err := add(lowerFolder, lowerPage); err != nil {
			return nil, err
		}
	}
	return paths, nil
}

// resolveFirstExistingViewPath 按候选顺序返回第一个可访问的视图文件。
func resolveFirstExistingViewPath(root string, names []string) (string, error) {
	for _, name := range names {
		resolved, err := resolveExistingViewPath(root, name)
		if err == nil {
			return resolved, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		return "", err
	}
	return "", os.ErrNotExist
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
	if ctx == nil {
		return threading.CompletedTask()
	}
	response := ctx.Response()
	if response == nil {
		return threading.CompletedTask()
	}
	if response.HasStarted() {
		return response.CompleteAsync()
	}
	response.StatusCode().Set(statusCode)
	return response.WriteAsync(message, "text/plain; charset=utf-8", "utf-8", requestCancellationToken(ctx))
}
