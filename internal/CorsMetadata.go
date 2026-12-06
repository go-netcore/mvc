// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

type CorsMetaData struct {
	_n		string
}

func (t *CorsMetaData) Ctor() {}

func (t *CorsMetaData) Ctor_(n string) { t._n = n}

func (t *CorsMetaData) PolicyName() string {
	return t._n
}


