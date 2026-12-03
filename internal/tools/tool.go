// Package tools is the base every MCP tool is built on. It mirrors
// mongodb-mcp-server's ToolBase and MongoDBToolBase (docs/architecture.md).
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/mongo"
)

// Category groups tools, as upstream does. This server has only mongodb tools.
type Category string

// CategoryMongoDB is the category of every tool here.
const CategoryMongoDB Category = "mongodb"

// OperationType is what a tool does to the database. Upstream's create,
// update, delete and connect types have no tools here.
type OperationType string

// Operation types.
const (
	OperationRead     OperationType = "read"
	OperationMetadata OperationType = "metadata"
)

// Def describes a tool with arguments of type In.
type Def[In any] struct {
	Name          string
	OperationType OperationType
	Description   string
	// Schema, if set, adjusts the input schema inferred from In.
	Schema  func(*jsonschema.Schema)
	Execute func(ctx context.Context, in In) (*mcp.CallToolResult, error)
}

// Tool is a tool's metadata plus the function that registers it.
type Tool struct {
	Name          string
	Category      Category
	OperationType OperationType
	register      func(s *mcp.Server, opts RegisterOptions)
}

// RegisterOptions are what every registered tool shares.
type RegisterOptions struct {
	Logger *slog.Logger
	// Timeout bounds a whole tool call, on top of each command's maxTimeMS.
	Timeout time.Duration
}

// Register adds the tool to s.
func (t Tool) Register(s *mcp.Server, opts RegisterOptions) {
	t.register(s, opts)
}

// New builds a Tool from its definition.
func New[In any](d Def[In]) Tool {
	return Tool{
		Name:          d.Name,
		Category:      CategoryMongoDB,
		OperationType: d.OperationType,
		register: func(s *mcp.Server, opts RegisterOptions) {
			schema, err := jsonschema.For[In](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
				reflect.TypeFor[EJSON](): {Type: "object"},
			}})
			if err != nil {
				panic(fmt.Sprintf("tool %s: %v", d.Name, err))
			}
			if d.Schema != nil {
				d.Schema(schema)
			}
			tool := &mcp.Tool{
				Name:        d.Name,
				Description: d.Description,
				InputSchema: schema,
				Annotations: annotations(d.Name, d.OperationType),
			}
			mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
				// The SDK decodes arguments through a map, which loses key order.
				if len(req.Params.Arguments) > 0 {
					if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
						return errorResult(d.Name, err), nil, nil
					}
				}
				ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
				defer cancel()
				start := time.Now()
				res, err := d.Execute(ctx, in)
				logCall(ctx, opts.Logger, d.Name, in, time.Since(start), err)
				if err != nil {
					return errorResult(d.Name, err), nil, nil
				}
				return res, nil, nil
			})
		},
	}
}

func annotations(name string, op OperationType) *mcp.ToolAnnotations {
	switch op {
	case OperationRead, OperationMetadata:
		return &mcp.ToolAnnotations{Title: name, ReadOnlyHint: true, DestructiveHint: new(false), OpenWorldHint: new(true)}
	default:
		panic("unknown operation type " + op)
	}
}

// logCall logs one line per call. Arguments other than the namespace and
// error messages are left out, since they can carry document values.
func logCall(ctx context.Context, logger *slog.Logger, tool string, in any, d time.Duration, err error) {
	attrs := []slog.Attr{slog.String("tool", tool), slog.Int64("duration_ms", d.Milliseconds())}
	if ns, ok := in.(namespaced); ok {
		db, coll := ns.namespace()
		attrs = append(attrs, slog.String("database", db), slog.String("collection", coll))
	}
	if err == nil {
		logger.LogAttrs(ctx, slog.LevelInfo, "tool call", attrs...)
		return
	}
	var terr *Error
	var cerr mongo.CommandError
	switch {
	case errors.As(err, &terr):
		attrs = append(attrs, slog.Int("error_code", int(terr.Code)))
	case errors.As(err, &cerr):
		attrs = append(attrs, slog.Int("mongodb_error_code", int(cerr.Code)))
	case errors.Is(err, context.DeadlineExceeded):
		attrs = append(attrs, slog.String("error", "timeout"))
	}
	logger.LogAttrs(ctx, slog.LevelWarn, "tool call failed", attrs...)
}
