// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/mvc/internal"
)

// DefaultMaxRequestBodySize 是 MVC 参数绑定默认接受的请求体上限。
const DefaultMaxRequestBodySize int64 = 28 << 20

// ControllerBuilder is an implementation of the IControllerBuilder used
// for registering controllers.
type ControllerBuilder struct {
	_cache   map[uint32]IControllerBase
	_options *Options
}

func (t *ControllerBuilder) Ctor() {
	t._cache = make(map[uint32]IControllerBase)
}

func (t *ControllerBuilder) Ctor_(options *Options) {
	t.Ctor()
	t._options = options
}

func (t *ControllerBuilder) AddController(c IControllerBase) {
	if c == nil || (reflect.ValueOf(c).Kind() == reflect.Ptr && reflect.ValueOf(c).IsNil()) {
		panic("AddController: controller cannot be nil")
	}
	t._cache[core.GetType(c).Guid()] = c
}

// SetMaxRequestBodySize 配置 MVC 参数绑定的请求体上限。
func (t *ControllerBuilder) SetMaxRequestBodySize(size int64) {
	if size <= 0 {
		panic("SetMaxRequestBodySize: size must be greater than zero")
	}
	if t._options == nil {
		t._options = &Options{}
	}
	t._options.MaxRequestBodySize = size
}

func (t *ControllerBuilder) maxRequestBodySize() int64 {
	if t == nil || t._options == nil || t._options.MaxRequestBodySize <= 0 {
		return DefaultMaxRequestBodySize
	}
	return t._options.MaxRequestBodySize
}

func (t *ControllerBuilder) Build() collection.List[*ActionDescriptor] {
	var r collection.List[*ActionDescriptor]
	options := t._options
	if options == nil {
		options = &Options{}
	}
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
		b := core.New[*internal.RouteBuilder](core.GetType(c), options.Lower)
		c.Routing(b)
		b.Build()
		typ, policy := c.Authorize()
		cors := c.Cors()
		descriptions := b.ActionDescriptions()
		for _, d := range descriptions {
			d.View().Set(d.ControllerType().AssignableTo(core.TypeOf[IController]()))
			d.Authorization(uint(typ), policy)
			d.Cors(cors)
			r.Add(d)
		}
	}
	return r
}
