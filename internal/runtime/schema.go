package runtime

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var compiledSchemas sync.Map // schema text -> *jsonschema.Schema

// ConformsToSchema reports whether document is valid JSON that satisfies the
// JSON Schema. Backends that can enforce a schema do so themselves; this is the
// check for output that arrived without enforcement, so "already valid" means
// valid against the real schema and not merely parseable.
func ConformsToSchema(schema string, document []byte) error {
	compiled, err := compile(schema)
	if err != nil {
		return err
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(document))
	if err != nil {
		return fmt.Errorf("runtime: output is not valid JSON: %w", err)
	}
	if err := compiled.Validate(value); err != nil {
		return fmt.Errorf("runtime: output does not match the schema: %w", err)
	}
	return nil
}

func compile(schema string) (*jsonschema.Schema, error) {
	if cached, ok := compiledSchemas.Load(schema); ok {
		return cached.(*jsonschema.Schema), nil
	}
	document, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		return nil, fmt.Errorf("runtime: invalid schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("schema.json", document); err != nil {
		return nil, fmt.Errorf("runtime: invalid schema: %w", err)
	}
	compiled, err := compiler.Compile("schema.json")
	if err != nil {
		return nil, fmt.Errorf("runtime: invalid schema: %w", err)
	}
	compiledSchemas.Store(schema, compiled)
	return compiled, nil
}
