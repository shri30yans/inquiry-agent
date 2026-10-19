package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type ToolRegistry struct{ tools map[string]Tool }

func NewToolRegistry(tools ...Tool) (*ToolRegistry, error) {
	r := &ToolRegistry{tools: make(map[string]Tool, len(tools))}
	for _, tool := range tools {
		if tool == nil {
			return nil, errors.New("runtime: nil tool")
		}
		definition := tool.Definition()
		if definition.Name == "" || !json.Valid(definition.InputSchema) {
			return nil, errors.New("runtime: tool requires a name and valid JSON schema")
		}
		if _, exists := r.tools[definition.Name]; exists {
			return nil, fmt.Errorf("runtime: duplicate tool %q", definition.Name)
		}
		r.tools[definition.Name] = tool
	}
	return r, nil
}

func (r *ToolRegistry) allowed(names []string) ([]ToolDefinition, error) {
	allowed := make(map[string]struct{}, len(names))
	for _, name := range names {
		allowed[name] = struct{}{}
	}
	definitions := make([]ToolDefinition, 0, len(allowed))
	for name := range allowed {
		tool, ok := r.tools[name]
		if !ok {
			return nil, fmt.Errorf("runtime: published Agent allows unknown tool %q", name)
		}
		definitions = append(definitions, tool.Definition())
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].Name < definitions[j].Name })
	return definitions, nil
}

func (r *ToolRegistry) get(name string) (Tool, bool) { tool, ok := r.tools[name]; return tool, ok }

func (r *ToolRegistry) Names() []string {
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
