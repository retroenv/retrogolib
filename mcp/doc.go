// Package mcp provides a Model Context Protocol (MCP) server toolkit.
// It lets a Go program expose tools, resources, and prompts to AI agents.
// The package uses only the Go standard library and implements protocol
// revision 2026-07-28.
//
// The stdio transport runs with Serve. The client sends one JSON-RPC message
// per line on standard input, and the server answers on standard output.
// Serve closes its input. Close must interrupt a pending read.
//
//	srv := mcp.New(logger, mcp.Options{
//		Name:    "example",
//		Version: "1.0.0",
//	})
//
//	type greetArgs struct {
//		Name string `json:"name" description:"Name of the person."`
//	}
//	err := mcp.AddTypedTool(srv, mcp.Tool{
//		Name:        "greet",
//		Description: "Greet a person by name.",
//	}, func(ctx context.Context, req mcp.ToolRequest, in greetArgs) (string, error) {
//		return "Hello, " + in.Name + "!", nil
//	})
//	if err != nil {
//		return err
//	}
//	return srv.Serve(ctx, os.Stdin, os.Stdout)
//
// AddTypedTool checks arguments against a supplied or generated input schema.
// A supplied output schema is checked on each successful result. Set
// TypedToolOptions.GenerateOutputSchema to generate an object result schema
// with OutputSchemaFor. Output schemas allow null for nil fields, slices,
// maps, and byte slices. Input schemas keep their existing null rules.
//
// TypedToolOptions.Content adds image or other content after the JSON text.
// Typed results keep the encoded JSON and copy content buffers before cleanup.
// TypedToolOptions.Middleware wraps each validated call through result
// encoding and content creation. It can set a context and release resources
// after the complete result is built. Handlers and callbacks must be safe
// for concurrent use.
//
// Server.AddRawTool registers handlers that receive raw JSON.
// AddTypedResultTool registers handlers that decode typed input and build a
// ToolResult. All tool calls check the registered input schema. Successful tool
// results must match the output schema if one is set. See package jsonschema
// for supported keywords and limits.
//
// The streamable HTTP transport runs with Handler. Both transports share the
// same Server, so one registration serves both.
//
// MaxConcurrentRequests limits active requests across both transports.
//
// The package does not implement the legacy initialize handshake, protocol
// sessions, ping, logging/setLevel, the HTTP+SSE transport, multi round-trip
// requests, subscriptions, tasks, SSE responses, or authentication. Clients
// that send initialize receive an UnsupportedProtocolVersion error.
// Send logs to stderr; stdout carries MCP messages only.
package mcp
