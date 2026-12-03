package read

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

type countArgs struct {
	tools.CollArgs
	Query tools.EJSON `json:"query,omitempty" jsonschema:"A filter/query parameter. Allows users to filter the documents to count. Matches the syntax of the filter argument of db.collection.count()."`
}

// Count returns the count tool.
func Count(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[countArgs]{
		Name:          "count",
		OperationType: tools.OperationRead,
		Description:   "Gets the number of documents in a MongoDB collection using db.collection.count() and query as an optional filter parameter",
		Execute: func(ctx context.Context, a countArgs) (*mcp.CallToolResult, error) {
			query, err := a.Query.Document("query")
			if err != nil {
				return nil, err
			}
			if err := m.CheckQuery(query, nil); err != nil {
				return nil, err
			}
			cmd := bson.D{{Key: "count", Value: a.Collection}, {Key: "query", Value: query}}
			if err := m.CheckIndex(ctx, a.Database, a.Collection, "count", cmd); err != nil {
				return nil, err
			}
			n, err := m.Collection(a.Database, a.Collection).CountDocuments(ctx, query, options.Count().SetMaxTime(m.MaxTime()))
			if err != nil {
				return nil, err
			}
			text := fmt.Sprintf("Found %d documents in the collection %q", n, a.Collection)
			if a.Query.Given() {
				text += " that matched the query"
			}
			return tools.Text(text + "."), nil
		},
	})
}
