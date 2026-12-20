package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/retroenv/retrogolib/app/log"
)

// Serve reads one JSON-RPC message per line from r and writes the responses
// to w. stdout carries MCP messages only, so callers must log to stderr.
// It returns when r reaches EOF, after the in-flight handlers have stopped.
// A message that exceeds MaxMessageSize gets an error response, and Serve
// then continues with the next line. Serve owns and closes r. Close must
// interrupt a pending read. Cancellation or a response write failure
// closes r to stop the read loop.
func (s *Server) Serve(ctx context.Context, r io.ReadCloser, w io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	closeInput := sync.OnceValue(r.Close)
	stopClose := context.AfterFunc(ctx, func() {
		_ = closeInput()
	})
	defer stopClose()

	conn := &connection{
		cancel: cancel,
		server: s,

		w: w,

		inflight: map[string]context.CancelFunc{},

		lastRequest:   time.Now(),
		requestTokens: float64(s.opts.StdioRequestsPerSecond),
	}

	var wg sync.WaitGroup
	readErr := s.readRequests(ctx, conn, &wg, r)
	if ctx.Err() != nil && errors.Is(readErr, ctx.Err()) {
		readErr = nil
	}

	if readErr != nil || s.opts.CancelOnEOF {
		cancel()
	}

	wg.Wait()

	return errors.Join(conn.writeErr, readErr, closeInput())
}

func (s *Server) readRequests(ctx context.Context, conn *connection, wg *sync.WaitGroup, r io.Reader) error {
	reader := bufio.NewReaderSize(r, 64<<10)
	for ctx.Err() == nil {
		line, err := readLine(reader, s.opts.MaxMessageSize)
		if cancelErr := ctx.Err(); cancelErr != nil {
			return fmt.Errorf("reading input: %w", cancelErr)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				if len(line) > 0 {
					s.handleMessage(ctx, conn, wg, line)
				}

				return nil
			}
			if errors.Is(err, ErrMessageTooLarge) {
				conn.reject(ctx, nil, "message_too_large", Error{
					Code:    CodeInvalidRequest,
					Message: "message too large",
				})
				continue
			}
			return fmt.Errorf("reading input: %w", err)
		}

		s.handleMessage(ctx, conn, wg, line)
	}

	return nil
}

// handleMessage processes one JSON-RPC message line.
func (s *Server) handleMessage(ctx context.Context, conn *connection, wg *sync.WaitGroup, line []byte) {
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}

	msg, rpcErr := parseMessage(line)
	if rpcErr != nil {
		conn.writeError(ctx, nil, rpcErr)
		return
	}

	if !msg.hasID() {
		switch {
		case msg.Method == methodCancelled:
			conn.cancelRequest(ctx, msg.Params)

		case strings.HasPrefix(msg.Method, "notifications/"):
			// Unknown notifications get no response.

		default:
			conn.writeError(ctx, nil, &Error{
				Code:    CodeInvalidRequest,
				Message: "Invalid Request: id missing",
			})
		}

		return
	}
	s.admitRequest(ctx, conn, wg, msg)
}

func (s *Server) admitRequest(ctx context.Context, conn *connection, wg *sync.WaitGroup, msg message) {
	key := requestKey(msg.ID)
	allowed := conn.allowRequest(time.Now())
	if conn.hasInFlight(key) {
		conn.reject(ctx, nil, "duplicate_request", Error{
			Code:    CodeInvalidRequest,
			Message: "Invalid Request: id is in use by a request in progress",
		})
		return
	}
	reason, rejection := s.requestRejection(allowed)
	if rejection != nil {
		conn.reject(ctx, msg.ID, reason, *rejection)

		return
	}

	reqCtx, cancelReq := context.WithCancel(ctx)
	conn.track(key, cancelReq)
	wg.Go(func() {
		defer conn.server.releaseRequest()
		defer cancelReq()
		defer conn.untrack(key)
		s.dispatch(reqCtx, conn, msg)
	})
}

func (s *Server) requestRejection(allowed bool) (string, *Error) {
	if !s.tryAcquireRequest() {
		return "server_busy", &Error{
			Code:    CodeInternal,
			Message: "server busy: maximum concurrent requests reached",
		}
	}
	if !allowed {
		s.releaseRequest()
		return "rate_limited", &Error{
			Code:    CodeRateLimited,
			Message: "request rate limit exceeded",
		}
	}
	return "", nil
}

// connection carries the per-connection state of the stdio transport.
type connection struct {
	cancel context.CancelFunc
	server *Server

	w        io.Writer
	writeErr error
	writeMu  sync.Mutex

	cancelMu sync.Mutex
	inflight map[string]context.CancelFunc

	lastRequest   time.Time
	requestTokens float64
}

func (c *connection) allowRequest(now time.Time) bool {
	rate := float64(c.server.opts.StdioRequestsPerSecond)
	if rate <= 0 {
		return true
	}
	c.requestTokens = min(rate, c.requestTokens+now.Sub(c.lastRequest).Seconds()*rate)
	c.lastRequest = now
	if c.requestTokens < 1 {
		return false
	}
	c.requestTokens--

	return true
}

func (c *connection) hasInFlight(id string) bool {
	c.cancelMu.Lock()
	defer c.cancelMu.Unlock()

	_, ok := c.inflight[id]

	return ok
}

// track registers a request after the read loop accepts it.
func (c *connection) track(id string, cancel context.CancelFunc) {
	c.cancelMu.Lock()
	c.inflight[id] = cancel
	c.cancelMu.Unlock()
}

// untrack removes the cancellation entry of a finished request.
func (c *connection) untrack(id string) {
	c.cancelMu.Lock()
	delete(c.inflight, id)
	c.cancelMu.Unlock()
}

// cancelRequest cancels the in-flight request referenced by a
// notifications/cancelled message.
func (c *connection) cancelRequest(ctx context.Context, params json.RawMessage) {
	var body struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if err := json.Unmarshal(params, &body); err != nil {
		c.server.logger.DebugContext(ctx, "Cancelling request: invalid params", log.Err(err))
		return
	}

	c.cancelMu.Lock()
	cancel, ok := c.inflight[requestKey(body.RequestID)]
	c.cancelMu.Unlock()

	if ok {
		cancel()
	}
}

// progressFn builds the progress callback for a request. The callback does
// nothing without a connection or a progress token, and after the request
// context ends.
func (c *connection) progressFn(ctx context.Context, token json.RawMessage) func(float64, float64, string) {
	if c == nil || len(token) == 0 {
		return func(float64, float64, string) {}
	}

	return func(current, total float64, message string) {
		if ctx.Err() != nil {
			return
		}
		c.writeProgress(ctx, token, current, total, message)
	}
}

// writeProgress sends a notifications/progress message for the given token.
func (c *connection) writeProgress(ctx context.Context, token json.RawMessage, current, total float64, message string) {
	params := map[string]any{
		"progressToken": token,
		"progress":      current,
	}
	if total >= 0 {
		params["total"] = total
	}

	if message != "" {
		params["message"] = message
	}

	c.writeJSON(ctx, notificationEnvelope{
		JSONRPC: "2.0",
		Method:  methodProgress,
		Params:  params,
	})
}

// writeResult serializes and writes one result response. When the result
// cannot be encoded, it writes an internal error, so that the client does not
// wait for a response that never comes.
func (c *connection) writeResult(ctx context.Context, id json.RawMessage, result any) {
	data, rpcErr := c.server.encodeResult(ctx, id, result)
	if rpcErr != nil {
		c.writeError(ctx, id, rpcErr)
		return
	}
	c.writeLine(ctx, data)
}

// writeError serializes and writes one error response.
func (c *connection) writeError(ctx context.Context, id json.RawMessage, rpcErr *Error) {
	c.writeJSON(ctx, errorEnvelope{
		JSONRPC: "2.0",
		ID:      id,
		Error:   rpcErr,
	})
}

// writeJSON serializes one message and writes it as a single line.
func (c *connection) writeJSON(ctx context.Context, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		c.server.logger.WarnContext(ctx, "Encoding message", log.Err(err))
		return
	}
	c.writeLine(ctx, data)
}

// writeLine writes one encoded message and its line terminator.
func (c *connection) writeLine(ctx context.Context, data []byte) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if c.writeErr != nil {
		return
	}
	data = append(data, '\n')
	n, err := c.w.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}

	if err != nil {
		c.writeErr = fmt.Errorf("writing MCP response: %w", err)
		if c.cancel != nil {
			c.cancel()
		}

		c.server.logger.WarnContext(ctx, "Writing response", log.Err(err))
	}
}

func (c *connection) reject(ctx context.Context, id json.RawMessage, reason string, rpcErr Error) {
	c.writeError(ctx, id, c.admissionError(reason, rpcErr))
}

func (c *connection) admissionError(reason string, rpcErr Error) *Error {
	if customize := c.server.opts.StdioAdmissionError; customize != nil {
		if custom := customize(reason, rpcErr); custom != nil {
			return custom
		}
	}

	return &rpcErr
}

// readLine reads one line from the reader and enforces the message size
// limit. It returns the line without the trailing newline. On EOF with a
// partial line, it returns the partial line together with io.EOF.
func readLine(reader *bufio.Reader, maxSize int) ([]byte, error) {
	var line []byte
	for {
		part, err := reader.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("reading message: %w", err)
		}

		length := len(line) + len(part)
		if len(part) > 0 && part[len(part)-1] == '\n' {
			length--
		}

		if length > maxSize {
			if errors.Is(err, bufio.ErrBufferFull) {
				discardLine(reader)
			}

			return nil, ErrMessageTooLarge
		}

		line = append(line, part...)
		switch {
		case err == nil:
			return bytes.TrimSuffix(line, []byte{'\n'}), nil

		case errors.Is(err, io.EOF):
			return line, io.EOF

		default:
			// bufio.ErrBufferFull: read the next slice of the same line.
		}
	}
}

// discardLine skips the rest of the current line. A read error stays for the
// next read to report.
func discardLine(reader *bufio.Reader) {
	for {
		_, err := reader.ReadSlice('\n')
		if !errors.Is(err, bufio.ErrBufferFull) {
			return
		}
	}
}
