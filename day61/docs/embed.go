package docs

import _ "embed"

// OpenAPISpec contains the generated OpenAPI 3.0.3 JSON specification for addis-eats-api.
//
//go:embed openapi.json
var OpenAPISpec []byte
