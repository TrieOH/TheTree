// Package spec exposes the service's OpenAPI 3.1 specification, embedded
// from api-spec.gen.yml (bundled by `just gen`) and served at /docs/openapi.yml.
package spec

import _ "embed"

//go:embed api-spec.gen.yml
var OpenAPISpec []byte
