// Package spec exposes the service's OpenAPI specification, embedded from
// gen/api-spec.yml (bundled by ts gen).
package spec

import _ "embed"

//go:embed gen/api-spec.yml
var OpenAPISpec []byte
