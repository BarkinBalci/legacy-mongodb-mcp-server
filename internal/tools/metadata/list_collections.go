package metadata

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

type listCollectionsArgs struct {
	tools.DBArgs
}

type collection struct {
	Name string `json:"name"`
}

// ListCollections returns the list-collections tool.
func ListCollections(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[listCollectionsArgs]{
		Name:          "list-collections",
		OperationType: tools.OperationMetadata,
		Description:   "List all collections for a given database",
		Execute: func(ctx context.Context, a listCollectionsArgs) (*mcp.CallToolResult, error) {
			docs, err := m.Cursor(ctx, a.Database, bson.D{{Key: "listCollections", Value: 1}, {Key: "cursor", Value: bson.D{}}})
			if err != nil {
				return nil, err
			}
			if len(docs) == 0 {
				return tools.Text("Found 0 collections for the requested database."), nil
			}
			colls := make([]collection, len(docs))
			for i, d := range docs {
				name, _ := d.Lookup("name").StringValueOK()
				colls[i] = collection{Name: name}
			}
			data, err := tools.JSON(struct {
				Database    string       `json:"database"`
				Collections []collection `json:"collections"`
			}{a.Database, colls})
			if err != nil {
				return nil, err
			}
			return tools.Untrusted(fmt.Sprintf("Found %d collections in the requested database.", len(colls)), data), nil
		},
	})
}
