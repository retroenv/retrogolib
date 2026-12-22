package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/retroenv/retrogolib/app/log"
)

// Tool describes a tool the server exposes to agents. InputSchema must be a
// JSON Schema object with "type": "object" at the root. When InputSchema is
// empty, AddRawTool sets a schema that accepts any object.
type Tool struct {
	Name         string           `json:"name"`
	Title        string           `json:"title,omitempty"`
	Description  string           `json:"description,omitempty"`
	InputSchema  json.RawMessage  `json:"inputSchema"`
	OutputSchema json.RawMessage  `json:"outputSchema,omitempty"`
	Annotations  *ToolAnnotations `json:"annotations,omitempty"`
}

// ToolAnnotations carries optional hints about tool behavior.
type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint,omitempty"`
	IdempotentHint  bool   `json:"idempotentHint,omitempty"`
	DestructiveHint *bool  `json:"destructiveHint,omitempty"`
	OpenWorldHint   *bool  `json:"openWorldHint,omitempty"`
}

// ToolHandler executes one tool call.
type ToolHandler func(ctx context.Context, req ToolRequest) (*ToolResult, error)

// ToolRequest carries the parsed arguments and metadata of a tools/call request.
type ToolRequest struct {
	Arguments json.RawMessage
	Meta      Meta

	// Progress sends a notifications/progress message for the request. It is
	// never nil. It does nothing when the request has no progress token, on
	// the HTTP transport, and after the request ends. A negative total means
	// that the total is not known.
	Progress func(current, total float64, message string)
}

// ToolResult is the result of a tool execution.
type ToolResult struct {
	Content           []Content `json:"content"`
	StructuredContent any       `json:"structuredContent,omitempty"`
	IsError           bool      `json:"isError"`
}

// AddRawTool registers a tool with its call handler. When the tool has no input
// schema, AddRawTool sets a schema that accepts any object. It returns
// jsonschema.ErrInvalidSchema when the schema or a header annotation is
// invalid. The server checks the input before the call. If the tool has an
// output schema, successful results must include matching structured content.
func (s *Server) AddRawTool(t Tool, h ToolHandler) error {
	return s.addTool(t, func(_ *Schema) ToolHandler {
		return h
	}, nil)
}

// Tools returns independent copies of the tool definitions in registration order.
func (s *Server) Tools() []Tool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tools := make([]Tool, 0, len(s.tools))
	for _, entry := range s.tools {
		tools = append(tools, cloneTool(entry.tool))
	}

	return tools
}

// CallTool executes a registered tool without a transport. A missing or unknown
// name returns a protocol error. Handler failures set IsError on the result.
// The caller can supply req.Progress to receive progress updates during the call.
func (s *Server) CallTool(ctx context.Context, name string, req ToolRequest) (*ToolResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	progress := req.Progress
	req.Progress = func(current, total float64, message string) {
		if progress != nil && ctx.Err() == nil {
			progress(current, total, message)
		}
	}
	result, rpcErr := s.invokeTool(ctx, name, req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	return result, nil
}

// toolListResult builds the tools/list result in registration order.
func (s *Server) toolListResult() *toolListResult {
	return &toolListResult{
		ResultType: resultTypeComplete,
		Tools:      s.Tools(),
		TTLMs:      s.opts.ListTTL.Milliseconds(),
		CacheScope: s.opts.CacheScope,
		Meta:       s.serverInfo,
	}
}

func (s *Server) addTool(t Tool, build func(*Schema) ToolHandler,
	failure func(context.Context, ToolFailureStage, error) *ToolResult) error {

	if t.Name == "" {
		return ErrEmptyName
	}

	headers, err := prepareToolSchemas(&t)
	if err != nil {
		return err
	}
	input, err := s.compileToolSchema(t.InputSchema)
	if err != nil {
		return fmt.Errorf("compiling input schema: %w", err)
	}
	var output *Schema
	if len(t.OutputSchema) > 0 {
		output, err = s.compileToolSchema(t.OutputSchema)
		if err != nil {
			return fmt.Errorf("compiling output schema: %w", err)
		}
	}

	t = cloneTool(t)

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, entry := range s.tools {
		if entry.tool.Name == t.Name {
			return ErrDuplicateTool
		}
	}

	s.tools = append(s.tools, toolEntry{
		failure: failure,
		handler: build(output),

		input:  input,
		output: output,

		headers: headers,
		tool:    t,
	})

	return nil
}

// compileToolSchema compiles a schema and applies the number limit of the server.
func (s *Server) compileToolSchema(raw json.RawMessage) (*Schema, error) {
	schema, err := CompileSchema(raw)
	if err != nil {
		return nil, err
	}
	schema.validator = schema.validator.WithMaxExponentDigits(s.opts.MaxNumberExponentDigits)

	return schema, nil
}

// callToolResult executes the named tool and builds its wire result.
func (s *Server) callToolResult(ctx context.Context, body toolCallParams, meta Meta, conn *connection) (any, *Error) {
	result, rpcErr := s.invokeTool(ctx, body.Name, ToolRequest{
		Arguments: body.Arguments,
		Meta:      meta,
		Progress:  conn.progressFn(ctx, meta.ProgressToken),
	})
	if rpcErr != nil {
		return nil, rpcErr
	}

	content := result.Content
	if content == nil {
		content = []Content{}
	}

	return &toolCallResult{
		ResultType:        resultTypeComplete,
		Content:           content,
		StructuredContent: result.StructuredContent,
		IsError:           result.IsError,
		Meta:              s.serverInfo,
	}, nil
}

func (s *Server) invokeTool(ctx context.Context, name string, req ToolRequest) (*ToolResult, *Error) {
	if name == "" {
		return nil, invalidParamsError("Invalid params: name missing")
	}
	entry, ok := s.findTool(name)
	if !ok {
		return nil, invalidParamsError("Unknown tool: " + name)
	}
	if len(req.Arguments) == 0 {
		req.Arguments = json.RawMessage(`{}`)
	}

	return s.executeTool(ctx, entry, req), nil
}

// executeTool runs a tool handler and converts errors and panics into
// isError tool results.
func (s *Server) executeTool(ctx context.Context, entry toolEntry, req ToolRequest) (result *ToolResult) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.WarnContext(ctx, "Tool handler panicked",
				log.String("tool", entry.tool.Name),
				log.Object("panic", r),
				log.String("stack", string(debug.Stack())),
			)
			result = Errorf("internal error: %v", r)
		}
	}()

	if err := validateToolArguments(entry.input, req.Arguments); err != nil {
		return toolFailure(ctx, entry.failure, ToolFailureInput, err)
	}

	res, err := entry.handler(ctx, req)
	if err != nil {
		return Errorf("%v", err)
	}

	if res == nil {
		res = &ToolResult{}
	}

	if entry.output != nil && !res.IsError {
		data, err := json.Marshal(res.StructuredContent)
		if res.StructuredContent == nil {
			err = errors.New("structured content is required by the output schema")
		}

		if err == nil {
			err = validateToolOutput(entry.output, data)
		}

		if err != nil {
			return toolFailure(ctx, entry.failure, ToolFailureOutput, err)
		}

		validated := *res
		validated.StructuredContent = json.RawMessage(data)
		res = &validated
	}

	return res
}

// findTool locates a registered tool.
func (s *Server) findTool(name string) (toolEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, entry := range s.tools {
		if entry.tool.Name == name {
			return entry, true
		}
	}

	return toolEntry{}, false
}

// Errorf builds a tool result that reports a tool execution error.
func Errorf(format string, args ...any) *ToolResult {
	return &ToolResult{
		Content: []Content{Text(fmt.Sprintf(format, args...))},
		IsError: true,
	}
}

type toolCallParams struct {
	Arguments json.RawMessage `json:"arguments"`
	Name      string          `json:"name"`
}

type toolEntry struct {
	failure func(context.Context, ToolFailureStage, error) *ToolResult
	handler ToolHandler

	input  *Schema
	output *Schema

	headers []paramHeader
	tool    Tool
}

// toolListResult is the wire form of a tools/list result.
type toolListResult struct {
	ResultType string          `json:"resultType"`
	Tools      []Tool          `json:"tools"`
	TTLMs      int64           `json:"ttlMs"`
	CacheScope CacheScope      `json:"cacheScope"`
	Meta       json.RawMessage `json:"_meta,omitempty"`
}

// toolCallResult is the wire form of a tools/call result.
type toolCallResult struct {
	ResultType        string          `json:"resultType"`
	Content           []Content       `json:"content"`
	StructuredContent any             `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError"`
	Meta              json.RawMessage `json:"_meta,omitempty"`
}

func parseToolCallParams(params json.RawMessage) (toolCallParams, *Error) {
	var body toolCallParams
	if err := json.Unmarshal(params, &body); err != nil {
		return body, invalidParamsError("Invalid params")
	}
	if len(body.Arguments) > 0 && !bytes.HasPrefix(bytes.TrimSpace(body.Arguments), []byte{'{'}) {
		return body, invalidParamsError("arguments must be an object")
	}
	return body, nil
}

func validateToolArguments(schema *Schema, argumentsRaw json.RawMessage) error {
	if !bytes.HasPrefix(bytes.TrimSpace(argumentsRaw), []byte{'{'}) {
		return errors.New("invalid arguments: expected an object")
	}
	if err := schema.Validate(argumentsRaw); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}

	return nil
}

func cloneTool(tool Tool) Tool {
	tool.InputSchema = bytes.Clone(tool.InputSchema)
	tool.OutputSchema = bytes.Clone(tool.OutputSchema)
	if tool.Annotations != nil {
		annotations := *tool.Annotations
		if annotations.DestructiveHint != nil {
			value := *annotations.DestructiveHint
			annotations.DestructiveHint = &value
		}

		if annotations.OpenWorldHint != nil {
			value := *annotations.OpenWorldHint
			annotations.OpenWorldHint = &value
		}

		tool.Annotations = &annotations
	}

	return tool
}
