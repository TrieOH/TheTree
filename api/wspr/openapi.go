// Package spec exposes the service's OpenAPI specification, embedded from
// api-spec.gen.yml (bundled by ts gen).
package spec

import _ "embed"

//go:embed api-spec.gen.yml
var OpenAPISpec []byte
