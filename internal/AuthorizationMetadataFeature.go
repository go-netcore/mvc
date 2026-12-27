// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/abs/security/authorization"

var _ authorization.IAuthorizationMetadataFeature = (*AuthorizationMetadataFeature)(nil)

// AuthorizationMetadataFeature describes the authorization requirement attached
// to an endpoint.
type AuthorizationMetadataFeature struct {
	_type   uint
	_policy string
}

func (t *AuthorizationMetadataFeature) Ctor() {}

func (t *AuthorizationMetadataFeature) Ctor_(typ uint, policy string) {
	t._type = typ
	t._policy = policy
}

// AuthorizeType returns the authorization type associated with the endpoint.
func (t *AuthorizationMetadataFeature) AuthorizeType() uint {
	return t._type
}

// Policy returns the policy name associated with the endpoint.
func (t *AuthorizationMetadataFeature) Policy() string {
	return t._policy
}
