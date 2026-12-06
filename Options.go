// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package mvc

type Options struct {
	Lower              bool
	MaxRequestBodySize int64
}

func (t *Options) Ctor() {}
