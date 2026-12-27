// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"reflect"

	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection/generic"
)

type DefaultTypeActivatorCache struct {
	_cache generic.ConcurrentDictionary[uint32, *activationPlan]
}

func (t *DefaultTypeActivatorCache) Ctor() {}

func (t *DefaultTypeActivatorCache) CreateInstance(services core.IServiceProvider, implementationType core.Type, args ...any) any {
	if services == nil || implementationType == nil {
		return nil
	}
	plan := t.activationPlan(implementationType)
	if plan == nil {
		return nil
	}
	instance, ok := t.create(services, plan, args, nil)
	if !ok {
		panic("cannot create instance of [" + implementationType.FullName() + "]: no constructor matches the provided and resolved arguments")
	}
	if instance == nil {
		panic("cannot create instance of [" + implementationType.FullName() + "]: constructor resolved to nil")
	}
	return instance
}

func (t *DefaultTypeActivatorCache) activationPlan(typ core.Type) *activationPlan {
	if typ == nil {
		return nil
	}
	guid := typ.Guid()
	if plan, ok := t._cache.TryGet(guid); ok {
		return plan
	}
	plan := newActivationPlan(typ)
	actual, _ := t._cache.GetOrAdd(guid, plan)
	return actual
}

func (t *DefaultTypeActivatorCache) create(
	services core.IServiceProvider,
	plan *activationPlan,
	provided []any,
	stack map[uint32]bool) (any, bool) {
	if plan == nil {
		return nil, false
	}
	if stack != nil {
		if stack[plan._guid] {
			panic("circular dependency while creating instance of [" + plan._type.FullName() + "]")
		}
		stack[plan._guid] = true
		defer delete(stack, plan._guid)
	}
	if len(plan._constructors) == 0 {
		return plan.newZeroValueInstance(), true
	}
	for index := range plan._constructors {
		constructor := &plan._constructors[index]
		values, ok := t.resolveConstructorArgs(services, plan, constructor, provided, &stack)
		if !ok {
			continue
		}
		return plan.invoke(constructor, values), true
	}
	return nil, false
}

func (t *DefaultTypeActivatorCache) resolveConstructorArgs(
	services core.IServiceProvider,
	owner *activationPlan,
	constructor *activationConstructor,
	provided []any,
	stack *map[uint32]bool) ([]any, bool) {
	parameters := constructor._params
	if len(provided) > len(parameters) {
		return nil, false
	}
	if len(parameters) == 0 {
		return nil, len(provided) == 0
	}

	values := make([]any, len(parameters))
	var assigned []bool
	if len(provided) > 0 {
		assigned = make([]bool, len(parameters))
		providedIndex := 0
		for index, parameter := range parameters {
			if providedIndex >= len(provided) {
				break
			}
			arg := provided[providedIndex]
			if arg == nil {
				return nil, false
			}
			if reflect.TypeOf(arg).AssignableTo(parameter.ReflectionReference()) {
				values[index] = arg
				assigned[index] = true
				providedIndex++
			}
		}
		if providedIndex != len(provided) {
			return nil, false
		}
	}

	for index, parameter := range parameters {
		if assigned != nil && assigned[index] {
			continue
		}
		value := services.GetService(parameter)
		if value == nil {
			childStack := *stack
			if childStack == nil {
				childStack = make(map[uint32]bool, 2)
				childStack[owner._guid] = true
				*stack = childStack
			}
			dependencyPlan := t.activationPlan(parameter)
			if dependencyPlan == nil {
				return nil, false
			}
			var ok bool
			value, ok = t.create(services, dependencyPlan, nil, childStack)
			if !ok {
				return nil, false
			}
		}
		if value == nil || !reflect.TypeOf(value).AssignableTo(parameter.ReflectionReference()) {
			return nil, false
		}
		values[index] = value
	}
	return values, true
}
