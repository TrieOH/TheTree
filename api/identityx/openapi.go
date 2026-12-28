// Package spec exposes the service's OpenAPI 3.1 specification, embedded
// from gen/api-spec.yml (api-spec.yml bundled with its problems by
// tools/problemgen) and served by the harness at /docs/openapi.yml.
package spec

import _ "embed"

// OpenAPISpec is the service's OpenAPI 3.1 specification, bundled.
//
//go:embed gen/api-spec.yml
var OpenAPISpec []byte
