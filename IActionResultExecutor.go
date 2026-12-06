// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

import (
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/mvc/internal"
)

type IActionResultExecutor[TResult IActionResult] interface {
	ExecuteAsync(internal.ActionContext, TResult) threading.Task
}
