package mcp

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/app/log"
	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/mcp/jsonschema"
)

type unsupportedPattern string

type unsupportedPatternArgs struct {
	Name unsupportedPattern `json:"name"`
}

func (unsupportedPattern) JSONSchema() json.RawMessage {
	return json.RawMessage(`{"type":"string","pattern":".*"}`)
}

func echoUnsupportedPattern(_ context.Context, _ ToolRequest, in unsupportedPatternArgs) (string, error) {
	return string(in.Name), nil
}

func TestGeneratedToolRejectsUnsupportedKeywordAtRegistration(t *testing.T) {
	server := newTestServer(t)
	err := AddTypedTool(server, Tool{Name: "unsupported_pattern"}, echoUnsupportedPattern)
	assert.ErrorIs(t, err, jsonschema.ErrInvalidSchema)
}

func TestUncompiledSchemaDoesNotPanic(t *testing.T) {
	var absent *Schema
	assert.ErrorIs(t, absent.Validate(json.RawMessage(`null`)), jsonschema.ErrInvalidSchema)
	var empty Schema
	assert.ErrorIs(t, empty.Validate(json.RawMessage(`null`)), jsonschema.ErrInvalidSchema)
}

func TestGeneratedSchemaKeepsExactNumericTags(t *testing.T) {
	type limits struct {
		Value uint64 `json:"value" enum:"9007199254740993,18446744073709551615" minimum:"9007199254740993" maximum:"18446744073709551615"`
	}

	raw, err := SchemaFor(reflect.TypeFor[limits]())
	assert.NoError(t, err)
	schema, err := CompileSchema(raw)
	assert.NoError(t, err)
	for _, value := range []string{`{"value":9007199254740993}`, `{"value":18446744073709551615}`} {
		assert.NoError(t, schema.Validate(json.RawMessage(value)))
	}

	for _, value := range []string{`{"value":9007199254740992}`, `{"value":18446744073709551614}`} {
		assert.Error(t, schema.Validate(json.RawMessage(value)))
	}
}

func TestSchemaAnnotationsDoNotChangeValidation(t *testing.T) {
	raw := json.RawMessage(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$comment":"test","title":"test","description":"test","default":null,"examples":[null],"readOnly":true,"writeOnly":false,"deprecated":false,"contentEncoding":"base64","contentMediaType":"image/png","x-mcp-header":"label"}`)
	schema, err := CompileSchema(raw)
	assert.NoError(t, err)
	assert.NoError(t, schema.Validate(json.RawMessage(`"not base64"`)))
}

func TestToolCallExponentLimit(t *testing.T) {
	// The exponent is zero, so that the test can decode the result to a float64.
	number := func(digits int) string {
		return `1e` + strings.Repeat("0", digits)
	}
	tests := []struct {
		name      string
		option    int
		arguments string
		output    string
		want      string
	}{
		{name: "default at limit", arguments: number(100), output: number(100)},
		{name: "default above limit", arguments: number(101), output: `1`,
			want: "invalid arguments: value.a has an exponent with more than 100 digits"},
		{name: "default output above limit", arguments: `1`, output: number(101),
			want: "result does not match its schema: value.a has an exponent with more than 100 digits"},
		{name: "raised limit", option: 150, arguments: number(150), output: number(150)},
		{name: "above raised limit", option: 150, arguments: number(151), output: `1`,
			want: "invalid arguments: value.a has an exponent with more than 150 digits"},
		{name: "lower limit", option: 2, arguments: number(3), output: `1`,
			want: "invalid arguments: value.a has an exponent with more than 2 digits"},
		{name: "negative option", option: -1, arguments: number(101), output: `1`,
			want: "invalid arguments: value.a has an exponent with more than 100 digits"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(log.NewTestLogger(t), Options{MaxNumberExponentDigits: tt.option})
			schema := json.RawMessage(`{"type":"object","properties":{"a":{"type":"number"}}}`)
			assert.NoError(t, s.AddRawTool(Tool{
				Name:         "number",
				InputSchema:  schema,
				OutputSchema: schema,
			}, func(_ context.Context, _ ToolRequest) (*ToolResult, error) {
				return &ToolResult{StructuredContent: json.RawMessage(`{"a":` + tt.output + `}`)}, nil
			}))

			result := typedWireResult(t, s, "number", `{"a":`+tt.arguments+`}`)
			assert.Equal(t, tt.want != "", result.IsError)
			if tt.want != "" {
				assert.Equal(t, tt.want, result.Content[0].Text)
			}
		})
	}
}
