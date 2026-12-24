// Package api embeds the OpenAPI contract so it can be served to logged-in
// clients and agents at runtime without external files.
package api

import _ "embed"

//go:embed openapi.yaml
var OpenAPISpec []byte
