// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"bytes"
	"encoding"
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
	"github.com/go-netcore/core/collection/generic"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/routing"
)

type policyHandler func(context http.IHttpContext, parameter core.ParameterInfo) (any, error)
type ParameterVisitor struct {
	_methodHandler      map[methods.HttpMethod]policyHandler
	_contentTypeHandler map[string]policyHandler
	_bindings           generic.ConcurrentDictionary[reflect.Type, *parameterBinding]
}

type fieldBinding struct {
	index      int
	name       string
	fieldName  string
	fieldIndex int
	fieldType  reflect.Type
	source     string
	required   bool
}

type bindingState struct {
	_bits     uint64
	_overflow map[int]bool
}

func (t *bindingState) mark(binding fieldBinding) {
	if binding.index < 64 {
		t._bits |= uint64(1) << uint(binding.index)
		return
	}
	if t._overflow == nil {
		t._overflow = make(map[int]bool)
	}
	t._overflow[binding.index] = true
}

func (t *bindingState) has(binding fieldBinding) bool {
	if binding.index < 64 {
		return t._bits&(uint64(1)<<uint(binding.index)) != 0
	}
	return t._overflow != nil && t._overflow[binding.index]
}

func (t *bindingState) merge(other *bindingState) {
	if t == nil || other == nil {
		return
	}
	t._bits |= other._bits
	if other._overflow == nil {
		return
	}
	if t._overflow == nil {
		t._overflow = make(map[int]bool, len(other._overflow))
	}
	for index := range other._overflow {
		t._overflow[index] = true
	}
}

type parameterBinding struct {
	_bindings    []fieldBinding
	_plan        *activationPlan
	_constructor *activationConstructor
	_pointer     bool
	_err         error
}

func (t *parameterBinding) newTarget() reflect.Value {
	if t == nil || t._plan == nil {
		return reflect.Value{}
	}
	if t._constructor == nil {
		return t._plan.newPointerValue()
	}
	return t._plan.invokePointer(t._constructor, nil)
}

func (t *parameterBinding) parameterValue(target reflect.Value) any {
	if !target.IsValid() {
		return nil
	}
	if t._pointer {
		return target.Interface()
	}
	return target.Elem().Interface()
}

var textUnmarshalerType = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()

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

func (t *ParameterVisitor) bindQueryParameter(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, nil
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
	if err := t.bindQuery(context, target, binding._bindings, &state, false); err != nil {
		return nil, err
	}
	if err := validateRequired(binding._bindings, &state); err != nil {
		return nil, err
	}
	return binding.parameterValue(target), nil
}

func (t *ParameterVisitor) parameterBinding(parameter core.ParameterInfo) (*parameterBinding, error) {
	if parameter == nil || parameter.ParameterType() == nil {
		return nil, nil
	}
	parameterType := parameter.ParameterType()
	key := parameterType.ReflectionReference()
	if key == nil {
		return nil, nil
	}
	if cached, ok := t._bindings.TryGet(key); ok {
		return cached, cached._err
	}
	bindings, err := bindingsFor(parameter)
	entry := &parameterBinding{_bindings: bindings, _err: err}
	if err == nil {
		rt := key
		pointer := rt.Kind() == reflect.Pointer
		elementType := rt
		if pointer {
			elementType = rt.Elem()
		}
		pointerType := parameterType
		if !pointer {
			pointerType = core.GetType(reflect.New(elementType).Interface())
		}
		entry._plan = newActivationPlan(pointerType)
		if entry._plan != nil {
			entry._constructor = entry._plan.zeroArgumentConstructor()
		}
		entry._pointer = pointer
	}
	actual, _ := t._bindings.GetOrAdd(key, entry)
	return actual, actual._err
}

func (t *ParameterVisitor) bindQuery(context http.IHttpContext, result reflect.Value, bindings []fieldBinding, state *bindingState, explicitOnly bool) error {
	query := context.Request().Query().Get()
	for _, binding := range bindings {
		if binding.source == "body" || binding.source == "form" || binding.source == "route" {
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
		state.mark(binding)
		if len(values) == 0 {
			continue
		}
		if err := setParameterString(result, binding, values[0]); err != nil {
			return fmt.Errorf("field %q: %w", binding.name, err)
		}
	}
	return nil
}

func (t *ParameterVisitor) bindRoute(context http.IHttpContext, result reflect.Value, bindings []fieldBinding, state *bindingState) error {
	for _, binding := range bindings {
		if binding.source != "route" {
			continue
		}
		value, ok := routeValue(context, binding.name)
		if !ok {
			continue
		}
		state.mark(binding)
		if err := setParameterString(result, binding, value); err != nil {
			return fmt.Errorf("field %q: %w", binding.name, err)
		}
	}
	return nil
}

func routeValue(context http.IHttpContext, name string) (string, bool) {
	if context == nil || name == "" {
		return "", false
	}
	features := context.Features()
	if features == nil {
		return "", false
	}
	value := features.Get(core.TypeOf[routing.IRouteValuesFeature]())
	if value == nil {
		return "", false
	}
	feature, ok := value.(routing.IRouteValuesFeature)
	if !ok {
		panic("ParameterVisitor: stored feature does not implement routing.IRouteValuesFeature")
	}
	property := feature.RouteValues()
	if property == nil {
		return "", false
	}
	values := property.Get()
	if values == nil {
		return "", false
	}
	if value, ok := values[name]; ok {
		return value, true
	}
	var matched string
	found := false
	for key, value := range values {
		if !strings.EqualFold(key, name) {
			continue
		}
		if found {
			return "", false
		}
		matched = value
		found = true
	}
	return matched, found
}

func (t *ParameterVisitor) bindForm(context http.IHttpContext, result reflect.Value, bindings []fieldBinding, state *bindingState) error {
	formValues, err := requestFormValues(context)
	if err != nil {
		return err
	}
	return t.bindFormValues(context, formValues, result, bindings, state)
}

func (t *ParameterVisitor) bindFormValues(
	context http.IHttpContext,
	formValues form.IFormValues,
	result reflect.Value,
	bindings []fieldBinding,
	state *bindingState,
) error {
	query := context.Request().Query().Get()
	for _, binding := range bindings {
		if binding.source == "query" || binding.source == "route" {
			continue
		}
		if isFormFileBindingType(binding.fieldType) {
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
		state.mark(binding)
		if len(values) == 0 {
			continue
		}
		if err := setParameterString(result, binding, values[0]); err != nil {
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

func (t *ParameterVisitor) bindJSON(context http.IHttpContext, result reflect.Value, bindings []fieldBinding, state *bindingState) error {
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
	if !hasUnsupportedJSONBinding(bindings) {
		fieldState, queryConflict, ok := scanJSONBindings(body, bindings)
		if ok && !queryConflict {
			if err := json.Unmarshal(body, result.Interface()); err != nil {
				return err
			}
			for _, binding := range bindings {
				if binding.source != "query" && binding.source != "route" {
					continue
				}
				if err := setParameterField(result, binding, reflect.Zero(binding.fieldType)); err != nil {
					return fmt.Errorf("field %q: %w", binding.name, err)
				}
			}
			state.merge(&fieldState)
			return t.bindQuery(context, result, bindings, state, true)
		}
	}
	return t.bindJSONWithFields(context, body, result, bindings, state)
}

func (t *ParameterVisitor) bindJSONWithFields(context http.IHttpContext, body []byte, result reflect.Value, bindings []fieldBinding, state *bindingState) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("JSON request body must be an object")
	}
	hasQueryField := false
	for _, binding := range bindings {
		if binding.source != "query" && binding.source != "route" {
			continue
		}
		if removeJSONField(fields, binding.name) {
			hasQueryField = true
		}
		if removeJSONField(fields, binding.fieldName) {
			hasQueryField = true
		}
	}
	if hasQueryField {
		bodyFields, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(bodyFields, result.Interface()); err != nil {
			return err
		}
	} else if err := json.Unmarshal(body, result.Interface()); err != nil {
		return err
	}

	for _, binding := range bindings {
		switch binding.source {
		case "query", "route":
			if err := setParameterField(result, binding, reflect.Zero(binding.fieldType)); err != nil {
				return fmt.Errorf("field %q: %w", binding.name, err)
			}
		case "", "body":
			if raw, ok := jsonField(fields, binding.name); ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				state.mark(binding)
			}
		default:
			return fmt.Errorf("field %q has unsupported binding source %q for JSON", binding.name, binding.source)
		}
	}
	return t.bindQuery(context, result, bindings, state, true)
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
	if err := task.Result(); err != nil {
		return nil, err
	}
	return body, nil
}

func removeJSONField(fields map[string]json.RawMessage, name string) bool {
	if name == "" {
		return false
	}
	removed := false
	for key := range fields {
		if strings.EqualFold(key, name) {
			delete(fields, key)
			removed = true
		}
	}
	return removed
}

func setParameterField(target reflect.Value, field fieldBinding, value reflect.Value) error {
	if !target.IsValid() || target.Kind() != reflect.Pointer || target.IsNil() {
		return errors.New("parameter target must be a non-nil pointer")
	}
	destination := target.Elem().Field(field.fieldIndex)
	if !destination.IsValid() || !destination.CanSet() {
		return errors.New("parameter field cannot be assigned")
	}
	if !value.IsValid() {
		return errors.New("parameter value is invalid")
	}
	if !value.Type().AssignableTo(destination.Type()) {
		if !value.Type().ConvertibleTo(destination.Type()) {
			return fmt.Errorf("parameter value of type %s cannot be assigned to field of type %s", value.Type(), destination.Type())
		}
		value = value.Convert(destination.Type())
	}
	destination.Set(value)
	return nil
}

func setParameterString(target reflect.Value, field fieldBinding, value string) error {
	if !target.IsValid() || target.Kind() != reflect.Pointer || target.IsNil() {
		return errors.New("parameter target must be a non-nil pointer")
	}
	destination := target.Elem().Field(field.fieldIndex)
	if !destination.IsValid() || !destination.CanSet() {
		return errors.New("parameter field cannot be assigned")
	}
	return assignStringValue(value, destination)
}

func bindingsFor(parameter core.ParameterInfo) ([]fieldBinding, error) {
	if parameter == nil || parameter.ParameterType() == nil || !parameter.ParameterType().IsStruct() {
		return nil, nil
	}
	rtyp := parameter.ParameterType().DeclaringReference()
	if rtyp == nil || rtyp.Kind() != reflect.Struct {
		return nil, nil
	}
	bindings := make([]fieldBinding, 0, rtyp.NumField())
	for index := 0; index < rtyp.NumField(); index++ {
		field := rtyp.Field(index)
		if !field.IsExported() {
			continue
		}
		source := strings.ToLower(strings.TrimSpace(field.Tag.Get("from")))
		name := bindingFieldName(field, source)
		if name == "" || name == "-" {
			continue
		}
		required, err := bindingRequired(field)
		if err != nil {
			return nil, err
		}
		bindings = append(bindings, fieldBinding{
			index:      len(bindings),
			name:       name,
			fieldName:  field.Name,
			fieldIndex: index,
			fieldType:  field.Type,
			source:     source,
			required:   required,
		})
	}
	return bindings, nil
}

func bindingFieldName(field reflect.StructField, source string) string {
	jsonName := tagName(field.Tag.Get("json"))
	if jsonName != "" && jsonName != "-" {
		return jsonName
	}
	formName := tagName(field.Tag.Get("form"))
	if formName != "" && formName != "-" {
		return formName
	}
	if source != "" {
		return field.Name
	}
	if jsonName == "-" || formName == "-" {
		return "-"
	}
	return field.Name
}

func tagName(value string) string {
	name, _, _ := strings.Cut(value, ",")
	return strings.TrimSpace(name)
}

func bindingRequired(field reflect.StructField) (bool, error) {
	value := strings.TrimSpace(field.Tag.Get("required"))
	if value == "" {
		return false, nil
	}
	required, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("field %q has an invalid required tag %q", field.Name, value)
	}
	return required, nil
}

func validateRequired(bindings []fieldBinding, state *bindingState) error {
	for _, binding := range bindings {
		if binding.required && !state.has(binding) {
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
	raw := strings.TrimSpace(values[0])
	switch {
	case strings.EqualFold(raw, APPLICATION_JSON):
		return APPLICATION_JSON, nil
	case strings.EqualFold(raw, APPLICATION_X_WWW_FORM_UNLENCODED):
		return APPLICATION_X_WWW_FORM_UNLENCODED, nil
	case strings.EqualFold(raw, MULTIPART_FORM_DATA):
		return MULTIPART_FORM_DATA, nil
	}
	contentType, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return "", fmt.Errorf("invalid content-type %q: %w", values[0], err)
	}
	return strings.ToLower(strings.TrimSpace(contentType)), nil
}
