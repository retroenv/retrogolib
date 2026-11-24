package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// ToolMiddleware wraps execution after argument validation and decoding.
// It is applied once per valid request. Its handler includes result encoding,
// output validation, and content creation. It must be safe for concurrent use.
type ToolMiddleware func(name string, next ToolHandler) ToolHandler

// ToolFailureStage identifies where a typed tool call failed.
type ToolFailureStage string

const (
	ToolFailureInput   ToolFailureStage = "input"
	ToolFailureHandler ToolFailureStage = "handler"
	ToolFailureOutput  ToolFailureStage = "output"
)

// TypedToolOptions configures typed tool results and execution.
// AddTypedTool accepts at most one options value.
type TypedToolOptions[Out any] struct {
	// Content adds items after the JSON text item. It runs only after a
	// successful handler result passes its output schema. The result copies
	// its content buffers before middleware cleanup.
	Content func(Out) []Content
	// GenerateOutputSchema derives a schema from Out when OutputSchema is
	// absent. Leave it false for existing tools with scalar results.
	GenerateOutputSchema bool

	// Failure builds an error result. Return nil to use the default result.
	Failure func(context.Context, ToolFailureStage, error) *ToolResult

	Middleware ToolMiddleware
}

// TypedResultOptions configures a typed handler that builds its tool result.
type TypedResultOptions struct {
	Failure    func(context.Context, ToolFailureStage, error) *ToolResult
	Middleware ToolMiddleware
}

// AddTypedTool registers a typed handler and checks every call against its input
// schema, whether supplied or generated. A supplied output schema is checked
// on each success. Options can generate it and add content or middleware.
// The output becomes structured content and JSON text. Handler errors become
// isError results. The server also returns encoding and output validation
// errors as isError results.
func AddTypedTool[In, Out any](s *Server, t Tool, h func(context.Context, ToolRequest, In) (Out, error),
	options ...TypedToolOptions[Out]) error {

	if len(options) > 1 {
		return errors.New("expected at most one typed tool options value")
	}
	var opts TypedToolOptions[Out]
	if len(options) == 1 {
		opts = options[0]
	}

	if len(t.OutputSchema) == 0 && opts.GenerateOutputSchema {
		schema, err := OutputSchemaFor(reflect.TypeFor[Out]())
		if err != nil {
			return fmt.Errorf("generating output schema: %w", err)
		}
		t.OutputSchema = schema
	}

	return registerTypedTool(s, t, h, opts.Middleware, opts.Failure, func(schema *Schema, out Out) (*ToolResult, error) {
		return encodeTypedResult(schema, opts.Content, out)
	})
}

// AddTypedResultTool registers a handler with typed input and a custom tool result.
func AddTypedResultTool[In any](s *Server, t Tool, h func(context.Context, ToolRequest, In) (*ToolResult, error),
	opts TypedResultOptions) error {

	return registerTypedTool(s, t, h, opts.Middleware, opts.Failure, func(_ *Schema, out *ToolResult) (*ToolResult, error) {
		return out, nil
	})
}

type typedTool[In, Out any] struct {
	handler    func(context.Context, ToolRequest, In) (Out, error)
	middleware ToolMiddleware
	name       string

	failure func(context.Context, ToolFailureStage, error) *ToolResult
	result  func(Out) (*ToolResult, error)
}

type typedCall[In, Out any] struct {
	input In
	tool  *typedTool[In, Out]
}

func (t *typedTool[In, Out]) call(ctx context.Context, req ToolRequest) (*ToolResult, error) {
	var in In
	decoder := json.NewDecoder(bytes.NewReader(req.Arguments))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		return toolFailure(ctx, t.failure, ToolFailureInput, fmt.Errorf("invalid arguments: %w", err)), nil
	}

	call := typedCall[In, Out]{
		input: in,
		tool:  t,
	}
	handler := call.execute
	if t.middleware != nil {
		handler = t.middleware(t.name, handler)
	}

	return handler(ctx, req)
}

func (c typedCall[In, Out]) execute(ctx context.Context, req ToolRequest) (*ToolResult, error) {
	out, err := c.tool.handler(ctx, req, c.input)
	if err != nil {
		return toolFailure(ctx, c.tool.failure, ToolFailureHandler, err), nil
	}
	result, err := c.tool.result(out)
	if err != nil && c.tool.failure != nil {
		return toolFailure(ctx, c.tool.failure, ToolFailureOutput, err), nil
	}

	return result, err
}

func registerTypedTool[In, Out any](s *Server, t Tool, h func(context.Context, ToolRequest, In) (Out, error),
	middleware ToolMiddleware, failure func(context.Context, ToolFailureStage, error) *ToolResult,
	encode func(*Schema, Out) (*ToolResult, error)) error {

	if len(t.InputSchema) == 0 {
		schema, err := SchemaFor(reflect.TypeFor[In]())
		if err != nil {
			return fmt.Errorf("generating input schema: %w", err)
		}
		t.InputSchema = schema
	}

	return s.addTool(t, func(schema *Schema) ToolHandler {
		typed := typedTool[In, Out]{
			handler:    h,
			middleware: middleware,
			name:       t.Name,

			failure: failure,
			result:  func(out Out) (*ToolResult, error) { return encode(schema, out) },
		}
		return typed.call
	}, failure)
}

func toolFailure(ctx context.Context, failure func(context.Context, ToolFailureStage, error) *ToolResult,
	stage ToolFailureStage, err error) *ToolResult {

	if failure != nil {
		if result := failure(ctx, stage, err); result != nil {
			return result
		}
	}

	return Errorf("%v", err)
}

func encodeTypedResult[Out any](schema *Schema, contentFor func(Out) []Content, out Out) (*ToolResult, error) {
	data, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("encoding tool result: %w", err)
	}
	if err := validateToolOutput(schema, data); err != nil {
		return nil, err
	}

	content := []Content{Text(string(data))}
	if contentFor != nil {
		for _, item := range contentFor(out) {
			content = append(content, item.clone())
		}
	}

	return &ToolResult{
		Content:           content,
		StructuredContent: json.RawMessage(data),
	}, nil
}

func validateToolOutput(schema *Schema, data json.RawMessage) error {
	if schema != nil {
		if err := schema.Validate(data); err != nil {
			return fmt.Errorf("result does not match its schema: %w", err)
		}
	}

	return nil
}
