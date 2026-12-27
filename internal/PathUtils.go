// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"path"
	"strings"
)

// joinRoutePath joins route fragments without producing duplicate separators.
// A leading slash is always present and trailing slashes are removed, matching
// the endpoint path normalization performed by the routing package.
func joinRoutePath(parts ...string) string {
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || part == "/" {
			continue
		}
		segments = append(segments, strings.Trim(part, "/"))
	}
	if len(segments) == 0 {
		return "/"
	}
	return normalizeEndpointPath(path.Join("/", strings.Join(segments, "/")))
}

func normalizeEndpointPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "/"
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	for len(value) > 1 && strings.HasSuffix(value, "/") {
		value = strings.TrimSuffix(value, "/")
	}
	return value
}
