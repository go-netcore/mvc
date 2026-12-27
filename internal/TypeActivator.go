// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"reflect"
	"sort"

	"github.com/go-netcore/core"
)

type activationConstructor struct {
	_method          reflect.Method
	_params          []core.Type
	_pointerReceiver bool
}

type activationPlan struct {
	_type         core.Type
	_guid         uint32
	_elementType  reflect.Type
	_pointer      bool
	_constructors []activationConstructor
}

func newActivationPlan(typ core.Type) *activationPlan {
	if typ == nil {
		return nil
	}
	rt := typ.ReflectionReference()
	if rt == nil {
		return nil
	}
	elementType := rt
	pointer := rt.Kind() == reflect.Pointer
	if pointer {
		elementType = rt.Elem()
	}
	constructors := typ.GetConstructors()
	plans := make([]activationConstructor, 0, len(constructors))
	for _, constructor := range constructors {
		if constructor == nil {
			continue
		}
		method := constructor.RuntimeMethodHandle()
		parameters := constructor.GetParameters(true)
		parameterTypes := make([]core.Type, len(parameters))
		for index, parameter := range parameters {
			if parameter != nil {
				parameterTypes[index] = parameter.ParameterType()
			}
		}
		plans = append(plans, activationConstructor{
			_method:          method,
			_params:          parameterTypes,
			_pointerReceiver: method.Type.In(0).Kind() == reflect.Pointer,
		})
	}
	sort.SliceStable(plans, func(i, j int) bool {
		return len(plans[i]._params) > len(plans[j]._params)
	})
	return &activationPlan{
		_type:         typ,
		_guid:         typ.Guid(),
		_elementType:  elementType,
		_pointer:      pointer,
		_constructors: plans,
	}
}

func (t *activationPlan) newZeroValueInstance() any {
	value := t.newPointerValue()
	if t._pointer {
		return value.Interface()
	}
	return value.Elem().Interface()
}

func (t *activationPlan) newPointerValue() reflect.Value {
	return reflect.New(t._elementType)
}

func (t *activationPlan) invokePointer(constructor *activationConstructor, args []any) reflect.Value {
	value := reflect.New(t._elementType)
	var callArgs []reflect.Value
	var receiver reflect.Value
	if constructor._pointerReceiver {
		receiver = value
	} else {
		receiver = value.Elem()
	}
	switch len(args) {
	case 0:
		var zero [1]reflect.Value
		zero[0] = receiver
		callArgs = zero[:]
	case 1:
		var one [2]reflect.Value
		one[0] = receiver
		one[1] = reflect.ValueOf(args[0])
		callArgs = one[:]
	default:
		callArgs = make([]reflect.Value, len(args)+1)
		callArgs[0] = receiver
		for index, arg := range args {
			callArgs[index+1] = reflect.ValueOf(arg)
		}
	}
	returns := constructor._method.Func.Call(callArgs)
	if len(returns) > 0 && returns[0].IsValid() && returns[0].Type().AssignableTo(t._elementType) {
		value.Elem().Set(returns[0])
	}
	return value
}

func (t *activationPlan) invoke(constructor *activationConstructor, args []any) any {
	value := t.invokePointer(constructor, args)
	if t._pointer {
		return value.Interface()
	}
	return value.Elem().Interface()
}

func (t *activationPlan) zeroArgumentConstructor() *activationConstructor {
	if t == nil {
		return nil
	}
	for index := range t._constructors {
		if len(t._constructors[index]._params) == 0 {
			return &t._constructors[index]
		}
	}
	return nil
}
