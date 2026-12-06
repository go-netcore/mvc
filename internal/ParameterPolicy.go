// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"encoding/json"
	"errors"
	"strconv"
)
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
	APPLICATION_JSON                 = "application/json"
	MULTIPART_FORM_DATA = "multipart/form-data"
)

const (
	__nil_body		string = "post method not allow nil body"
	__non_parm		string = "cannot found any parameter"
	__non_form		string = "http parameter error: content type [application/x-www-form-urlencoded] must have post form"
	__err_rev_type	string = "the object of receiving content-type 'multipart/form-data' must be assignable to form.IFormFil"
	__err_non_form	string = "not found form data"
)

func (t *ParameterPolicy) Ctor() {
	t.ParameterVisitor.Ctor()
	t._methodHandler[methods.GET]		= t.VisitGet
	t._methodHandler[methods.POST]		= t.VisitPost
	t._methodHandler[methods.PUT]		= t.VisitPut
	t._methodHandler[methods.DELETE]	= t.VisitDelete
	t._methodHandler[methods.OPTIONS]	= t.VisitOptions

	t._contentTypeHandler[APPLICATION_X_WWW_FORM_UNLENCODED]	= t.VisitXWWWFormUnEncoded
	t._contentTypeHandler[MULTIPART_FORM_DATA]					= t.VisitMultipartFormData
	t._contentTypeHandler[APPLICATION_JSON]						= t.VisitApplicationJson
}

func (t *ParameterPolicy) Create(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	return t.Visit(context, parameter)
}

func (t *ParameterVisitor) VisitXWWWFormUnEncoded(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	if context.Request().HasFormContentType() {
		result := core.CreateInstance(parameter.ParameterType())
		fields := parameter.ParameterType().GetFields()
		if context.Request().Form().Get().Count() == 0 {
			return nil, errors.New(__non_parm)
		}
		for _, v := range fields {
			var name string
			if field := v.Tag().Get("json"); field != "" {
				name = field
			} else {
				name = v.Name()
			}
			if q, ok := context.Request().Form().Get().TryGet(name); ok && len(q) > 0 {
				form := q[0]
				if len(form) > 0 {
					if p, err := t.convert(form, v.FieldType()); err == nil {
						v.SetValue(result, p)
					} else {
						return nil, err
					}
				}
			} else {
				if ok, err := strconv.ParseBool(v.Tag().Get("required")); err == nil && ok {
					return nil, errors.New("Field '" + name + "' is required")
				} else {
					continue
				}
			}
		}
		return result, nil
	}
	return nil, errors.New(__non_form)
}

func (t *ParameterVisitor) VisitMultipartFormData(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	if !parameter.ParameterType().AssignableTo(core.TypeOf[form.IFormFileValues]()) {
		return nil, errors.New(__err_rev_type)
	}
	if context.Request().HasFormContentType() {
		result, err := context.Request().Form().Get().Files()
		return result, err
	}
	return nil, errors.New(__err_non_form)
}

func (t *ParameterVisitor) VisitApplicationJson(context http.IHttpContext, parameter core.ParameterInfo) (any, error) {
	if parameter == nil {
		return nil, errors.New(__nil_body)
	}
	result, err := t.createGetParameter(context, parameter)
	if err == nil {
		body, err := context.Request().Body().Get().ReadToEnd()
		if err != nil { return nil, err }
		return result, json.Unmarshal(body, result)
	}
	return nil, err
	//cl := context.Request().ContentLength().Get()
	//if cl == 0 {
	//	return nil, errors.New(__non_parm)
	//}
	//if body, err := context.Request().Body().Get().ReadToEnd(); err == nil {
	//	if err := json.Unmarshal(body, result); err == nil {
	//		return result, nil
	//	} else {
	//		return nil, err
	//	}
	//} else {
	//	return nil, err
	//}
}
