package read

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

type estimatedCountArgs struct {
	tools.CollArgs
}

// EstimatedCount returns the estimated-count tool. It has no upstream
// counterpart (docs/design.md).
func EstimatedCount(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[estimatedCountArgs]{
		Name:          "estimated-count",
		OperationType: tools.OperationRead,
		Description:   "Gets the number of documents in a MongoDB collection from its metadata, without reading the documents. Use it instead of count for a whole collection.",
		Execute: func(ctx context.Context, a estimatedCountArgs) (*mcp.CallToolResult, error) {
			n, err := m.Collection(a.Database, a.Collection).EstimatedDocumentCount(ctx, options.EstimatedDocumentCount().SetMaxTime(m.MaxTime()))
			if err != nil {
				return nil, err
			}
			return tools.Text(fmt.Sprintf("Found an estimated %d documents in the collection %q.", n, a.Collection)), nil
		},
	})
}
