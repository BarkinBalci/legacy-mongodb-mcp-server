//go:build integration

package support

import (
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/config"
	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/server"
	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

// Config returns the default configuration for uri, as the server would load
// it with only MDB_MCP_CONNECTION_STRING set.
func Config(t *testing.T, uri string) config.Config {
	t.Helper()
	cfg, err := config.Load(map[string]string{"MDB_MCP_CONNECTION_STRING": uri})
	require.NoError(t, err)
	return cfg
}

// Connect starts the server with cfg over an in-memory transport and returns
// a client session to it.
func Connect(t *testing.T, cfg config.Config) *mcp.ClientSession {
	t.Helper()
	ctx := t.Context()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m, err := tools.Connect(ctx, cfg, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = m.Disconnect(ctx) })

	ct, st := mcp.NewInMemoryTransports()
	ss, err := server.New(cfg, m, "test", logger).Connect(ctx, st, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// Result is a tool result split into its parts.
type Result struct {
	IsError bool
	// Text is the first text block: the description or the error.
	Text string
	// Data is the content of the untrusted-data wrapper, or "" without one.
	Data string
}

// Call calls a tool and returns its result. Pass args as json.RawMessage
// when key order matters.
func Call(t *testing.T, cs *mcp.ClientSession, name string, args any) Result {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.NotEmpty(t, res.Content)
	r := Result{IsError: res.IsError, Text: res.Content[0].(*mcp.TextContent).Text}
	if len(res.Content) > 1 {
		r.Data = unwrap(t, res.Content[1].(*mcp.TextContent).Text)
	}
	return r
}

// JSON decodes the result's data into v.
func (r Result) JSON(t *testing.T, v any) {
	t.Helper()
	require.NoError(t, json.Unmarshal([]byte(r.Data), v), r.Data)
}

func unwrap(t *testing.T, text string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "\n\n<untrusted-user-data-")
	require.True(t, ok, text)
	tag, rest, ok := strings.Cut(rest, ">\n")
	require.True(t, ok, text)
	data, _, ok := strings.Cut(rest, "\n</untrusted-user-data-"+tag+">")
	require.True(t, ok, text)
	return data
}
