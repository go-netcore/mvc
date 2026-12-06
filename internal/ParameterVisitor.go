// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"errors"
	"strconv"
	"strings"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
)

type policyHandler func(context http.IHttpContext, parameter core.ParameterInfo) (any, error)
type ParameterVisitor struct {
	_methodHandler      map[methods.HttpMethod]policyHandler
	_contentTypeHandler map[string]policyHandler
}

func (t *ParameterVisitor) Ctor() {
	t._methodHandler = make(map[methods.HttpMethod]policyHandler)
	t._contentTypeHandler = make(map[string]policyHandler)
}

func (t *ParameterVisitor) Visit(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if fn, ok := t._methodHandler[context.Request().Method().Get()]; ok {
		return fn(context, parameter)
	}
	return nil, errors.New("unsupported method" + string(context.Request().Method().Get()))
}

func (t *ParameterVisitor) VisitContentType(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	content := context.Request().ContentType().Get()
	if len(content) > 0 {
		if fn, ok := t._contentTypeHandler[strings.Split(context.Request().ContentType().Get()[0], ";")[0]]; ok {
			return fn(context, parameter)
		} else {
			return nil, errors.New("unsupported content-type - " + context.Request().ContentType().Get()[0])
		}
	} else {
		return nil, errors.New("cannot found any content-type")
	}
}

func (t *ParameterVisitor) VisitGet(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.createGetParameter(context, parameter)
}

func (t *ParameterVisitor) VisitPost(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New("post method not allow nil body")
	}
	return t.VisitContentType(context, parameter)
}

func (t *ParameterVisitor) VisitPut(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New("put method not allow nil body")
	}
	return t.VisitContentType(context, parameter)
}

func (t *ParameterVisitor) VisitDelete(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.createGetParameter(context, parameter)
}

func (t *ParameterVisitor) VisitOptions(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.createGetParameter(context, parameter)
}

func (t *ParameterVisitor) createGetParameter(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, nil
	}
	method := context.Request().Method().Get()
	query := context.Request().Query().Get()
	fields := parameter.ParameterType().GetFields()
	result := core.CreateInstance(parameter.ParameterType())
	for _, v := range fields {
		if methods.IsPost(method) && v.Tag().Get("from") != "query" { continue }
		var name string
		if field := v.Tag().Get("json"); field != "" {
			name = field
		} else {
			name = v.Name()
		}
		if q, ok := query[name]; ok {
			if len(q) > 0 {
				if p, err := t.convert(q[0], v.FieldType()); err == nil {
					v.SetValue(result, p)
				} else {
					return nil, err
				}
			}
		} else {
			if ok, err := strconv.ParseBool(v.Tag().Get("required")); err == nil && ok {
				return nil, errors.New("the field '" + name + "' is required")
			} else {
				continue
			}
		}
	}
	return result, nil
}

func (t *ParameterVisitor) convert(v string, target core.Type) (any, error) {
	switch target.Name() {
	case "int":
		return strconv.Atoi(v)
	case "int8":
		i, err := strconv.ParseInt(v, 10, 8)
		return int8(i), err
	case "int16":
		i, err := strconv.ParseInt(v, 10, 16)
		return int16(i), err
	case "int32":
		i, err := strconv.ParseInt(v, 10, 32)
		return int32(i), err
	case "int64":
		i, err := strconv.ParseInt(v, 10, 64)
		return i, err
	case "string":
		return v, nil
	case "bool":
		return strconv.ParseBool(v)
	}
	return nil, errors.New("invalid struct field type")
}
