// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

type CorsMetaData struct {
	_n string
	_s bool
}

func (t *CorsMetaData) Ctor() {}

func (t *CorsMetaData) Ctor_(n string, s bool) {
	t._n = n
	t._s = s
}

func (t *CorsMetaData) PolicyName() string {
	return t._n
}

func (t *CorsMetaData) Skip() bool {
	return t._s
}
