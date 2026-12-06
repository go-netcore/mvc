// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "errors"
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
)

type ParameterPolicy struct {
	ParameterVisitor
}

const (
	APPLICATION_X_WWW_FORM_UNLENCODED = "application/x-www-form-urlencoded"
	APPLICATION_JSON                  = "application/json"
	MULTIPART_FORM_DATA               = "multipart/form-data"
)

const (
	__nil_body     string = "post method not allow nil body"
	__non_parm     string = "cannot found any parameter"
	__non_form     string = "http parameter error: content type [application/x-www-form-urlencoded] must have post form"
	__err_rev_type string = "the object of receiving content-type 'multipart/form-data' must be assignable to form.IFormFil"
	__err_non_form string = "not found form data"
)

func (t *ParameterPolicy) Ctor() {
	t.ParameterVisitor.Ctor()
	t._methodHandler[methods.GET] = t.VisitGet
	t._methodHandler[methods.POST] = t.VisitPost
	t._methodHandler[methods.PUT] = t.VisitPut
	t._methodHandler[methods.PATCH] = t.VisitPatch
	t._methodHandler[methods.DELETE] = t.VisitDelete
	t._methodHandler[methods.OPTIONS] = t.VisitOptions
	t._methodHandler[methods.HEAD] = t.VisitGet

	t._contentTypeHandler[APPLICATION_X_WWW_FORM_UNLENCODED] = t.VisitXWWWFormUnEncoded
	t._contentTypeHandler[MULTIPART_FORM_DATA] = t.VisitMultipartFormData
	t._contentTypeHandler[APPLICATION_JSON] = t.VisitApplicationJson
}

func (t *ParameterPolicy) Create(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.Visit(context, parameter)
}

// SetMaxRequestBodySize 配置所有结构化参数的请求体上限，0 表示不额外限制。
func (t *ParameterPolicy) SetMaxRequestBodySize(size int64) {
	if t == nil {
		return
	}
	t._maxBodySize = size
}

func (t *ParameterVisitor) VisitXWWWFormUnEncoded(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	if !context.Request().HasFormContentType() {
		return nil, errors.New(__non_form)
	}
	bindings, err := bindingsFor(parameter)
	if err != nil {
		return nil, err
	}
	target := createParameterInstance(parameter)
	seen := make(map[string]bool)
	if err := t.bindQuery(context, target, bindings, seen, true); err != nil {
		return nil, err
	}
	if err := t.bindForm(context, target, bindings, seen); err != nil {
		return nil, err
	}
	if err := validateRequired(bindings, seen); err != nil {
		return nil, err
	}
	return parameterValue(parameter, target), nil
}

func (t *ParameterVisitor) VisitMultipartFormData(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	if !parameter.ParameterType().AssignableTo(core.TypeOf[form.IFormFileValues]()) {
		return nil, errors.New(__err_rev_type)
	}
	if !context.Request().HasFormContentType() {
		return nil, errors.New(__err_non_form)
	}
	formValues, err := requestFormValues(context)
	if err != nil {
		return nil, err
	}
	return formValues.Files()
}

func (t *ParameterVisitor) VisitApplicationJson(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	bindings, err := bindingsFor(parameter)
	if err != nil {
		return nil, err
	}
	target := createParameterInstance(parameter)
	seen := make(map[string]bool)
	if err := t.bindJSON(context, target, bindings, seen); err != nil {
		return nil, err
	}
	if err := validateRequired(bindings, seen); err != nil {
		return nil, err
	}
	return parameterValue(parameter, target), nil
}
