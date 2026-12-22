package mcp

import (
	"encoding/json"
)

// ProtocolVersion is the MCP protocol revision this package implements.
const ProtocolVersion = "2026-07-28"

// Reserved _meta key names.
const (
	metaKeyClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaKeyClientInfo         = "io.modelcontextprotocol/clientInfo"
	metaKeyLogLevel           = "io.modelcontextprotocol/logLevel"
	metaKeyProgressToken      = "progressToken"
	metaKeyProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaKeyServerInfo         = "io.modelcontextprotocol/serverInfo"
)

// Implementation identifies a client or server implementation.
type Implementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Meta holds the per-request protocol metadata parsed from params._meta.
type Meta struct {
	ProtocolVersion    string
	ClientInfo         *Implementation
	ClientCapabilities json.RawMessage
	LogLevel           string
	ProgressToken      json.RawMessage
}

// versionData is the data member of an unsupported protocol version error.
type versionData struct {
	Supported []string `json:"supported"`
	Requested string   `json:"requested"`
}

// parseRequestMeta validates the protocol metadata of one request. A legacy
// initialize request gets an error that names the supported versions, because
// a legacy client cannot use this server and shows this message to the user.
func parseRequestMeta(msg message) (Meta, *Error) {
	if msg.Method == methodInitialize {
		return Meta{}, legacyInitializeError(msg.Params)
	}
	return parseMeta(msg.Params)
}

// parseMeta extracts and validates the required _meta fields from request
// params. The protocol version check happens here so every request follows
// the same rule.
func parseMeta(params json.RawMessage) (Meta, *Error) {
	var meta Meta

	var body struct {
		Meta json.RawMessage `json:"_meta"`
	}
	if len(params) == 0 {
		return meta, invalidParamsError("Invalid params: _meta missing")
	}
	if err := json.Unmarshal(params, &body); err != nil {
		return meta, invalidParamsError("Invalid params")
	}
	if len(body.Meta) == 0 {
		return meta, invalidParamsError("Invalid params: _meta missing")
	}

	return parseMetaFields(body.Meta)
}

// parseMetaFields extracts and validates the required _meta fields.
func parseMetaFields(raw json.RawMessage) (Meta, *Error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return Meta{}, invalidParamsError("Invalid params: _meta malformed")
	}

	version, rpcErr := parseProtocolVersion(fields)
	if rpcErr != nil {
		return Meta{}, rpcErr
	}
	capabilities, rpcErr := parseClientCapabilities(fields)
	if rpcErr != nil {
		return Meta{}, rpcErr
	}
	clientInfo, rpcErr := parseClientInfo(fields)
	if rpcErr != nil {
		return Meta{}, rpcErr
	}
	logLevel, rpcErr := parseLogLevel(fields)
	if rpcErr != nil {
		return Meta{}, rpcErr
	}

	return Meta{
		ProtocolVersion:    version,
		ClientInfo:         clientInfo,
		ClientCapabilities: capabilities,
		LogLevel:           logLevel,
		ProgressToken:      fields[metaKeyProgressToken],
	}, nil
}

func parseProtocolVersion(fields map[string]json.RawMessage) (string, *Error) {
	raw, ok := fields[metaKeyProtocolVersion]
	if !ok {
		return "", invalidParamsError("Invalid params: protocolVersion missing")
	}
	var version string
	if err := json.Unmarshal(raw, &version); err != nil || version == "" {
		return "", invalidParamsError("Invalid params: protocolVersion malformed")
	}
	if version != ProtocolVersion {
		return "", unsupportedVersionError(version)
	}
	return version, nil
}

func parseClientCapabilities(fields map[string]json.RawMessage) (json.RawMessage, *Error) {
	raw, ok := fields[metaKeyClientCapabilities]
	if !ok {
		return nil, invalidParamsError("Invalid params: clientCapabilities missing")
	}
	var capabilities map[string]json.RawMessage
	if err := json.Unmarshal(raw, &capabilities); err != nil || capabilities == nil {
		return nil, invalidParamsError("Invalid params: clientCapabilities malformed")
	}
	return raw, nil
}

func parseClientInfo(fields map[string]json.RawMessage) (*Implementation, *Error) {
	raw, ok := fields[metaKeyClientInfo]
	if !ok {
		return nil, nil
	}
	var infoFields map[string]json.RawMessage
	var info Implementation
	if json.Unmarshal(raw, &infoFields) != nil || json.Unmarshal(raw, &info) != nil ||
		!jsonStringField(infoFields, "name") || !jsonStringField(infoFields, "version") {

		return nil, invalidParamsError("Invalid params: clientInfo malformed")
	}
	return &info, nil
}

func parseLogLevel(fields map[string]json.RawMessage) (string, *Error) {
	raw, ok := fields[metaKeyLogLevel]
	if !ok {
		return "", nil
	}
	var level string
	if err := json.Unmarshal(raw, &level); err != nil || !validLogLevel(level) {
		return "", invalidParamsError("Invalid params: logLevel malformed")
	}
	return level, nil
}

func jsonStringField(fields map[string]json.RawMessage, name string) bool {
	raw, ok := fields[name]
	if !ok {
		return false
	}
	var value string

	return json.Unmarshal(raw, &value) == nil
}

func validLogLevel(level string) bool {
	switch level {
	case "debug", "info", "notice", "warning", "error", "critical", "alert", "emergency":
		return true
	default:
		return false
	}
}

// unsupportedVersionError builds the protocol version negotiation error.
func unsupportedVersionError(requested string) *Error {
	return &Error{
		Code:    CodeUnsupportedProtocolVersion,
		Message: "Unsupported protocol version",
		Data:    unsupportedVersionData(requested),
	}
}

// legacyInitializeError builds the error for a legacy initialize request. The
// message names the supported version, so that a legacy client can show a
// useful diagnostic.
func legacyInitializeError(params json.RawMessage) *Error {
	var body struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &body)

	return &Error{
		Code: CodeUnsupportedProtocolVersion,
		Message: "Unsupported protocol version: this server supports only MCP " + ProtocolVersion +
			" and does not implement the initialize handshake",
		Data: unsupportedVersionData(body.ProtocolVersion),
	}
}

// unsupportedVersionData builds the data member of a version error.
func unsupportedVersionData(requested string) versionData {
	return versionData{
		Supported: []string{ProtocolVersion},
		Requested: requested,
	}
}
