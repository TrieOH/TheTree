// Package spec exposes the service's OpenAPI 3.1 specification, embedded
// from gen/api-spec.yml (bundled by `just gen`) and served at /docs/openapi.yml.
package spec

import _ "embed"

//go:embed gen/api-spec.yml
var OpenAPISpec []byte
