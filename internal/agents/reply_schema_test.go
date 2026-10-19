package agents

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

// The enforced reply schema and the struct that decodes the reply must name the
// same fields, or enforcement would accept output the service then rejects.
func TestReplySchemaMatchesSuggestionFields(t *testing.T) {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal([]byte(runtime.ReplySchema), &schema); err != nil {
		t.Fatal(err)
	}
	var fields []string
	typ := reflect.TypeOf(Suggestion{})
	for i := 0; i < typ.NumField(); i++ {
		name := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		if name != "" && name != "-" && name != "tool_evidence" { // tool_evidence is added by the service, never by the model; "-" fields are internal
			fields = append(fields, name)
		}
	}
	var props []string
	for name := range schema.Properties {
		props = append(props, name)
	}
	sort.Strings(fields)
	sort.Strings(props)
	sort.Strings(schema.Required)
	if !reflect.DeepEqual(fields, props) || !reflect.DeepEqual(fields, schema.Required) {
		t.Fatalf("schema properties %v, required %v, Suggestion fields %v", props, schema.Required, fields)
	}
}
