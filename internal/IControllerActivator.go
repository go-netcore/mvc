// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
)

type IControllerActivator interface {
	Create(context http.IHttpContext, controllerType core.Type) any
}
