// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"errors"
	"net"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/core/threading"
)

var errRequestCanceled = errors.New("request binding was canceled")

// parameterBindingError 保留参数绑定的 HTTP 状态分类，供 ActionInvoker 统一输出。
type parameterBindingError struct {
	statusCode int
	canceled   bool
	err        error
}

func (t *parameterBindingError) Error() string {
	if t == nil || t.err == nil {
		return "parameter binding failed"
	}
	return t.err.Error()
}

func (t *parameterBindingError) Unwrap() error {
	if t == nil {
		return nil
	}
	return t.err
}

func classifyBindingError(err error) error {
	if err == nil {
		return nil
	}
	var bindingError *parameterBindingError
	if errors.As(err, &bindingError) {
		return err
	}
	if errors.Is(err, errRequestCanceled) {
		return &parameterBindingError{statusCode: 499, canceled: true, err: err}
	}
	if errors.Is(err, http.ErrRequestBodyTooLarge) || errors.Is(err, form.ErrBodyTooLarge) {
		return &parameterBindingError{statusCode: 413, err: err}
	}
	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		return &parameterBindingError{statusCode: 408, err: err}
	}
	return &parameterBindingError{statusCode: 400, err: err}
}

func bindingErrorStatus(err error) (int, bool) {
	var bindingError *parameterBindingError
	if !errors.As(err, &bindingError) || bindingError == nil {
		return 400, false
	}
	return bindingError.statusCode, bindingError.canceled
}

func taskError(task any) error {
	if failed, ok := task.(interface{ Error() error }); ok {
		return failed.Error()
	}
	return nil
}

func requestCancellationToken(context http.IHttpContext) *threading.CancellationToken {
	if context == nil {
		return nil
	}
	return context.RequestAborted().Get()
}

func requestCanceled(context http.IHttpContext) bool {
	token := requestCancellationToken(context)
	return token != nil && token.IsCancel()
}
