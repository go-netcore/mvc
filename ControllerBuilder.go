// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package mvc

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/go-netcore/abs/security/authorization"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/mvc/internal"
)

// ControllerBuilder is an implementation of the IControllerBuilder used
// for registering controllers.
type ControllerBuilder struct {
	_cache map[uint32]IControllerBase
	_lower bool
}

func (t *ControllerBuilder) Ctor() {
	t._cache = make(map[uint32]IControllerBase)
}

func (t *ControllerBuilder) Ctor_(lower bool) {
	t.Ctor()
	t._lower = lower
}

func (t *ControllerBuilder) AddController(c IControllerBase) {
	if c == nil || (reflect.ValueOf(c).Kind() == reflect.Ptr && reflect.ValueOf(c).IsNil()) {
		panic("AddController: controller cannot be nil")
	}
	t._cache[core.GetType(c).Guid()] = c
}

func (t *ControllerBuilder) Build() collection.List[*internal.ActionDescriptor] {
	var r collection.List[*internal.ActionDescriptor]
	keys := make([]uint32, 0, len(t._cache))
	for key := range t._cache {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		left, right := t._cache[keys[i]], t._cache[keys[j]]
		if left == nil || right == nil {
			return left != nil
		}
		leftName, rightName := core.GetType(left).FullName(), core.GetType(right).FullName()
		if leftName == rightName {
			return keys[i] < keys[j]
		}
		return leftName < rightName
	})
	for _, key := range keys {
		c := t._cache[key]
		if c == nil {
			panic(fmt.Sprintf("Build: controller registered with key %d is nil", key))
		}
		b := core.New[*internal.RouteBuilder](core.GetType(c), t._lower)
		c.Routing(b)
		b.Build()
		typ, policy := c.Authorize()
		cp, cs := c.Cors()
		cp = strings.TrimSpace(cp)
		if cs && cp != "" {
			panic("controller Cors: policy name cannot be combined with skip=true")
		}
		descriptions := b.ActionDescriptions()
		for _, d := range descriptions {
			d.View().Set(d.ControllerType().AssignableTo(core.TypeOf[IController]()))
			d.Authorization(uint(typ), policy)
			verifyAuthorization(d)
			d.Cors(cp, cs)
			r.Add(d)
		}
	}
	return r
}

func verifyAuthorization(descriptor *internal.ActionDescriptor) {
	typ := authorization.AuthorizeType(descriptor.AuthorizationType())
	policy := descriptor.AuthorizationPolicy()
	switch typ {
	case authorization.AllowAnonymous, authorization.Default:
		return
	case authorization.Policy:
		if strings.TrimSpace(policy) == "" {
			panic(fmt.Sprintf("controller %s Authorize: policy name cannot be empty when authorization type is Policy", descriptor.FullName()))
		}
	case authorization.Roles:
		if strings.TrimSpace(policy) == "" {
			panic(fmt.Sprintf("controller %s Authorize: policy name cannot be empty when authorization type is Roles", descriptor.FullName()))
		}
	default:
		panic(fmt.Sprintf("controller %s Authorize: unknown authorization type %d", descriptor.FullName(), typ))
	}
}
