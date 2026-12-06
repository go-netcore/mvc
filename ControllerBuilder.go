// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/collection"
	"github.com/go-netcore/mvc/internal"
)

// ControllerBuilder is an implementation of the IControllerBuilder used
// for registering controllers.
type ControllerBuilder struct {
	_cache		map[uint32]IControllerBase
	_options	*Options
}

func (t *ControllerBuilder) Ctor() {
	t._cache = make(map[uint32]IControllerBase)
}

func (t *ControllerBuilder) Ctor_(options *Options) {
	t.Ctor()
	t._options = options
}

func (t *ControllerBuilder) AddController(c IControllerBase) {
	t._cache[core.GetType(c).Guid()] = c
}

func (t *ControllerBuilder) Build() collection.List[*ActionDescriptor] {
	var r collection.List[*ActionDescriptor]
	for _, c := range t._cache {
		b := core.New[*internal.RouteBuilder](core.GetType(c), t._options.Lower)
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
