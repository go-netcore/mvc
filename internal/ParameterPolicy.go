// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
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
	__non_form     string = "http parameter error: content type [application/x-www-form-urlencoded] must have post form"
	__err_rev_type string = "the parameter receiving content-type 'multipart/form-data' must be assignable to form.IFormFileValues or be a structure"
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

func (t *ParameterVisitor) VisitXWWWFormUnEncoded(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	if !context.Request().HasFormContentType() {
		return nil, errors.New(__non_form)
	}
	binding, err := t.parameterBinding(parameter)
	if err != nil {
		return nil, err
	}
	if hasFormFileBinding(binding._bindings) {
		return nil, errors.New("multipart/form-data is required when the parameter contains form file fields")
	}
	target := binding.newTarget()
	var state bindingState
	if err := t.bindRoute(context, target, binding._bindings, &state); err != nil {
		return nil, err
	}
	if err := t.bindQuery(context, target, binding._bindings, &state, true); err != nil {
		return nil, err
	}
	if err := t.bindForm(context, target, binding._bindings, &state); err != nil {
		return nil, err
	}
	if err := validateRequired(binding._bindings, &state); err != nil {
		return nil, err
	}
	return binding.parameterValue(target), nil
}

func (t *ParameterVisitor) VisitMultipartFormData(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	if !context.Request().HasFormContentType() {
		return nil, errors.New(__err_non_form)
	}
	parameterType := parameter.ParameterType()
	if parameterType.AssignableTo(core.TypeOf[form.IFormFileValues]()) {
		markMultipartFilesForCleanup(context)
		formValues, err := requestFormValues(context)
		if err != nil {
			return nil, err
		}
		return formValues.Files()
	}
	if !parameterType.IsStruct() {
		return nil, errors.New(__err_rev_type)
	}

	binding, err := t.parameterBinding(parameter)
	if err != nil {
		return nil, err
	}
	target := binding.newTarget()
	var state bindingState
	if err := t.bindRoute(context, target, binding._bindings, &state); err != nil {
		return nil, err
	}
	if err := t.bindQuery(context, target, binding._bindings, &state, true); err != nil {
		return nil, err
	}
	markMultipartFilesForCleanup(context)
	formValues, err := requestFormValues(context)
	if err != nil {
		return nil, err
	}
	if err := t.bindFormValues(context, formValues, target, binding._bindings, &state); err != nil {
		return nil, err
	}
	if hasFormFileBinding(binding._bindings) {
		files, err := formValues.Files()
		if err != nil {
			return nil, err
		}
		if err := t.bindMultipartFiles(target, binding._bindings, &state, files); err != nil {
			return nil, err
		}
	}
	if err := validateRequired(binding._bindings, &state); err != nil {
		return nil, err
	}
	return binding.parameterValue(target), nil
}

func (t *ParameterVisitor) VisitApplicationJson(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	binding, err := t.parameterBinding(parameter)
	if err != nil {
		return nil, err
	}
	target := binding.newTarget()
	var state bindingState
	if err := t.bindJSON(context, target, binding._bindings, &state); err != nil {
		return nil, err
	}
	if err := t.bindRoute(context, target, binding._bindings, &state); err != nil {
		return nil, err
	}
	if err := validateRequired(binding._bindings, &state); err != nil {
		return nil, err
	}
	return binding.parameterValue(target), nil
}
