// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"reflect"
	"strconv"
	"strings"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type policyHandler func(context http.IHttpContext, parameter core.ParameterInfo) (any, error)
type ParameterVisitor struct {
	_methodHandler      map[methods.HttpMethod]policyHandler
	_contentTypeHandler map[string]policyHandler
	_maxBodySize        int64
}

type fieldBinding struct {
	name     string
	field    core.FieldInfo
	source   string
	required bool
}

func (t *ParameterVisitor) Ctor() {
	t._methodHandler = make(map[methods.HttpMethod]policyHandler)
	t._contentTypeHandler = make(map[string]policyHandler)
}

func (t *ParameterVisitor) Visit(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if context == nil || context.Request() == nil {
		return nil, errors.New("http request cannot be nil")
	}
	method := context.Request().Method().Get()
	if fn, ok := t._methodHandler[method]; ok {
		return fn(context, parameter)
	}
	return nil, fmt.Errorf("unsupported HTTP method %q", string(method))
}

func (t *ParameterVisitor) VisitContentType(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if err := t.checkRequestSize(context); err != nil {
		return nil, err
	}
	contentType, err := requestContentType(context)
	if err != nil {
		return nil, err
	}
	if fn, ok := t._contentTypeHandler[contentType]; ok {
		return fn(context, parameter)
	}
	if strings.HasSuffix(contentType, "+json") {
		return t.VisitApplicationJson(context, parameter)
	}
	return nil, errors.New("unsupported content-type - " + contentType)
}

func (t *ParameterVisitor) VisitGet(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.bindQueryParameter(context, parameter)
}

func (t *ParameterVisitor) VisitPost(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.visitBodyMethod(context, parameter, "post")
}

func (t *ParameterVisitor) VisitPut(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.visitBodyMethod(context, parameter, "put")
}

func (t *ParameterVisitor) VisitPatch(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.visitBodyMethod(context, parameter, "patch")
}

func (t *ParameterVisitor) VisitDelete(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.bindQueryParameter(context, parameter)
}

func (t *ParameterVisitor) VisitOptions(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.bindQueryParameter(context, parameter)
}

func (t *ParameterVisitor) visitBodyMethod(context http.IHttpContext, parameter core.ParameterInfo, method string) (any, error) {
	if parameter == nil {
		return nil, nil
	}
	return t.VisitContentType(context, parameter)
}

func (t *ParameterVisitor) checkRequestSize(context http.IHttpContext) error {
	if t == nil || t._maxBodySize <= 0 || context == nil || context.Request() == nil {
		return nil
	}
	length := context.Request().ContentLength().Get()
	if length > t._maxBodySize {
		return http.ErrRequestBodyTooLarge
	}
	return nil
}

func (t *ParameterVisitor) bindQueryParameter(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, nil
	}
	bindings, err := bindingsFor(parameter)
	if err != nil {
		return nil, err
	}
	target := createParameterInstance(parameter)
	seen := make(map[string]bool)
	if err := t.bindQuery(context, target, bindings, seen, false); err != nil {
		return nil, err
	}
	if err := validateRequired(bindings, seen); err != nil {
		return nil, err
	}
	return parameterValue(parameter, target), nil
}

func createParameterInstance(parameter core.ParameterInfo) any {
	parameterType := parameter.ParameterType()
	if parameterType.ReflectionReference().Kind() == reflect.Ptr {
		return core.CreateInstance(parameterType)
	}
	pointerType := core.GetType(reflect.New(parameterType.ReflectionReference()).Interface())
	return core.CreateInstance(pointerType)
}

func parameterValue(parameter core.ParameterInfo, target any) any {
	if parameter.ParameterType().ReflectionReference().Kind() == reflect.Ptr {
		return target
	}
	return reflect.ValueOf(target).Elem().Interface()
}

func (t *ParameterVisitor) bindQuery(context http.IHttpContext, result any, bindings []fieldBinding, seen map[string]bool, explicitOnly bool) error {
	query := context.Request().Query().Get()
	for _, binding := range bindings {
		if binding.source == "body" || binding.source == "form" {
			continue
		}
		if binding.source != "" && binding.source != "query" {
			return fmt.Errorf("field %q has unsupported binding source %q", binding.name, binding.source)
		}
		if explicitOnly && binding.source != "query" {
			continue
		}
		values, ok := query[binding.name]
		if !ok {
			continue
		}
		seen[binding.name] = true
		if len(values) == 0 {
			continue
		}
		value, err := t.convert(values[0], binding.field.FieldType())
		if err != nil {
			return fmt.Errorf("field %q: %w", binding.name, err)
		}
		if err := setParameterField(result, binding.field, value); err != nil {
			return fmt.Errorf("field %q: %w", binding.name, err)
		}
	}
	return nil
}

func (t *ParameterVisitor) bindForm(context http.IHttpContext, result any, bindings []fieldBinding, seen map[string]bool) error {
	formValues, err := requestFormValues(context)
	if err != nil {
		return err
	}
	query := context.Request().Query().Get()
	for _, binding := range bindings {
		if binding.source == "query" {
			continue
		}
		if binding.source != "" && binding.source != "form" && binding.source != "body" {
			return fmt.Errorf("field %q has unsupported binding source %q", binding.name, binding.source)
		}
		values, ok := formValues.TryGet(binding.name)
		if !ok {
			continue
		}
		// FormValues 会在 body 值之后合并 query 值。对于 POST/PUT/PATCH，
		// 只来自 query 的同名值不能作为表单字段绑定。
		queryValues := query[binding.name]
		if len(values) <= len(queryValues) {
			continue
		}
		seen[binding.name] = true
		if len(values) == 0 {
			continue
		}
		value, err := t.convert(values[0], binding.field.FieldType())
		if err != nil {
			return fmt.Errorf("field %q: %w", binding.name, err)
		}
		if err := setParameterField(result, binding.field, value); err != nil {
			return fmt.Errorf("field %q: %w", binding.name, err)
		}
	}
	return nil
}

type formParser interface {
	ParseFormAsync(*threading.CancellationToken) threading.TaskAny[form.IFormValues]
}

func requestFormValues(context http.IHttpContext) (form.IFormValues, error) {
	request := context.Request()
	if parser, ok := request.(formParser); ok {
		token := requestCancellationToken(context)
		if token != nil && token.IsCancel() {
			return nil, errRequestCanceled
		}
		task := parser.ParseFormAsync(token)
		if task == nil {
			return nil, errors.New("form parser returned a nil task")
		}
		task.Wait()
		if task.IsCanceled() {
			if requestCanceled(context) {
				return nil, errRequestCanceled
			}
			if err := taskError(task); err != nil {
				return nil, err
			}
			return nil, errors.New("form parsing was canceled")
		}
		values := task.Result()
		if values == nil {
			if requestCanceled(context) {
				return nil, errRequestCanceled
			}
			return nil, errors.New("form parser returned no values")
		}
		if err := values.LastError(); err != nil {
			return nil, fmt.Errorf("parse form: %w", err)
		}
		return values, nil
	}
	property := request.Form()
	if property == nil {
		return nil, errors.New("form data is not available")
	}
	values := property.Get()
	if values == nil {
		return nil, errors.New("form data is not available")
	}
	if err := values.LastError(); err != nil {
		return nil, fmt.Errorf("parse form: %w", err)
	}
	return values, nil
}

func (t *ParameterVisitor) bindJSON(context http.IHttpContext, result any, bindings []fieldBinding, seen map[string]bool) error {
	bodyReader := context.Request().Body().Get()
	if bodyReader == nil {
		return errors.New("request body is not available")
	}
	body, err := t.readRequestBody(context, bodyReader)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return errors.New("request body is empty")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("JSON request body must be an object")
	}
	filtered := make(map[string]json.RawMessage, len(fields))
	for key, value := range fields {
		filtered[key] = value
	}
	for _, binding := range bindings {
		if binding.source != "query" {
			continue
		}
		removeJSONField(filtered, binding.name)
		removeJSONField(filtered, binding.field.Name())
	}
	bodyFields, err := json.Marshal(filtered)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(bodyFields, result); err != nil {
		return err
	}

	for _, binding := range bindings {
		switch binding.source {
		case "query":
			if err := setParameterField(result, binding.field, reflect.Zero(binding.field.FieldType().ReflectionReference()).Interface()); err != nil {
				return fmt.Errorf("field %q: %w", binding.name, err)
			}
		case "", "body":
			if raw, ok := jsonField(fields, binding.name); ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				seen[binding.name] = true
			}
		default:
			return fmt.Errorf("field %q has unsupported binding source %q for JSON", binding.name, binding.source)
		}
	}
	return t.bindQuery(context, result, bindings, seen, true)
}

func (t *ParameterVisitor) readRequestBody(context http.IHttpContext, reader http.IBodyReader) ([]byte, error) {
	token := requestCancellationToken(context)
	if token != nil && token.IsCancel() {
		return nil, errRequestCanceled
	}
	var body []byte
	task := reader.ReadAsync(&body, token)
	if task == nil {
		return nil, errors.New("request body reader returned a nil task")
	}
	task.Wait()
	if err := taskError(task); err != nil {
		return nil, err
	}
	if task.IsCanceled() {
		if requestCanceled(context) {
			return nil, errRequestCanceled
		}
		return nil, errors.New("request body read was canceled")
	}
	if t._maxBodySize > 0 && int64(len(body)) > t._maxBodySize {
		return nil, http.ErrRequestBodyTooLarge
	}
	return body, nil
}

func removeJSONField(fields map[string]json.RawMessage, name string) {
	if name == "" {
		return
	}
	for key := range fields {
		if strings.EqualFold(key, name) {
			delete(fields, key)
		}
	}
}

func setParameterField(target any, field core.FieldInfo, value any) error {
	ref := reflect.ValueOf(target)
	if ref.Kind() != reflect.Ptr || ref.IsNil() {
		return errors.New("parameter target must be a non-nil pointer")
	}
	destination := ref.Elem().FieldByName(field.Name())
	if !destination.IsValid() || !destination.CanSet() {
		return errors.New("parameter field cannot be assigned")
	}
	destination.Set(reflect.ValueOf(value))
	return nil
}

func bindingsFor(parameter core.ParameterInfo) ([]fieldBinding, error) {
	if parameter == nil || parameter.ParameterType() == nil || !parameter.ParameterType().IsStruct() {
		return nil, nil
	}
	fields := parameter.ParameterType().GetFields()
	bindings := make([]fieldBinding, 0, len(fields))
	for _, field := range fields {
		name := bindingFieldName(field)
		if name == "" || name == "-" {
			continue
		}
		required, err := bindingRequired(field)
		if err != nil {
			return nil, err
		}
		bindings = append(bindings, fieldBinding{
			name:     name,
			field:    field,
			source:   strings.ToLower(strings.TrimSpace(field.Tag().Get("from"))),
			required: required,
		})
	}
	return bindings, nil
}

func bindingFieldName(field core.FieldInfo) string {
	if name := tagName(field.Tag().Get("json")); name != "" {
		return name
	}
	if name := tagName(field.Tag().Get("form")); name != "" {
		return name
	}
	return field.Name()
}

func tagName(value string) string {
	name, _, _ := strings.Cut(value, ",")
	return strings.TrimSpace(name)
}

func bindingRequired(field core.FieldInfo) (bool, error) {
	value := strings.TrimSpace(field.Tag().Get("required"))
	if value == "" {
		return false, nil
	}
	required, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("field %q has an invalid required tag %q", field.Name(), value)
	}
	return required, nil
}

func validateRequired(bindings []fieldBinding, seen map[string]bool) error {
	for _, binding := range bindings {
		if binding.required && !seen[binding.name] {
			return fmt.Errorf("the field %q is required", binding.name)
		}
	}
	return nil
}

func jsonField(fields map[string]json.RawMessage, name string) (json.RawMessage, bool) {
	if value, ok := fields[name]; ok {
		return value, true
	}
	for key, value := range fields {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return nil, false
}

func requestContentType(context http.IHttpContext) (string, error) {
	if context == nil || context.Request() == nil {
		return "", errors.New("http request cannot be nil")
	}
	values := context.Request().ContentType().Get()
	if len(values) == 0 || strings.TrimSpace(values[0]) == "" {
		return "", errors.New("cannot found any content-type")
	}
	contentType, _, err := mime.ParseMediaType(strings.TrimSpace(values[0]))
	if err != nil {
		return "", fmt.Errorf("invalid content-type %q: %w", values[0], err)
	}
	return strings.ToLower(strings.TrimSpace(contentType)), nil
}

func (t *ParameterVisitor) convert(value string, target core.Type) (any, error) {
	if target == nil {
		return nil, errors.New("target type cannot be nil")
	}
	switch target.Name() {
	case "int":
		return strconv.Atoi(value)
	case "int8":
		converted, err := strconv.ParseInt(value, 10, 8)
		return int8(converted), err
	case "int16":
		converted, err := strconv.ParseInt(value, 10, 16)
		return int16(converted), err
	case "int32":
		converted, err := strconv.ParseInt(value, 10, 32)
		return int32(converted), err
	case "int64":
		return strconv.ParseInt(value, 10, 64)
	case "uint":
		converted, err := strconv.ParseUint(value, 10, 0)
		return uint(converted), err
	case "uint8":
		converted, err := strconv.ParseUint(value, 10, 8)
		return uint8(converted), err
	case "uint16":
		converted, err := strconv.ParseUint(value, 10, 16)
		return uint16(converted), err
	case "uint32":
		converted, err := strconv.ParseUint(value, 10, 32)
		return uint32(converted), err
	case "uint64":
		return strconv.ParseUint(value, 10, 64)
	case "float32":
		converted, err := strconv.ParseFloat(value, 32)
		return float32(converted), err
	case "float64":
		return strconv.ParseFloat(value, 64)
	case "string":
		return value, nil
	case "bool":
		return strconv.ParseBool(value)
	}
	return nil, fmt.Errorf("unsupported struct field type %q", target.Name())
}
