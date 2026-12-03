// Package metadata holds the tools that read metadata and plans rather than
// documents, as upstream's tools/metadata.
package metadata

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

type listDatabasesArgs struct {
	tools.ConnArgs
}

type database struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// ListDatabases returns the list-databases tool.
func ListDatabases(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[listDatabasesArgs]{
		Name:          "list-databases",
		OperationType: tools.OperationMetadata,
		Description:   "List all databases for a MongoDB connection",
		Execute: func(ctx context.Context, _ listDatabasesArgs) (*mcp.CallToolResult, error) {
			res, err := m.Command(ctx, "admin", bson.D{{Key: "listDatabases", Value: 1}})
			if err != nil {
				return nil, err
			}
			arr, _ := res.Lookup("databases").ArrayOK()
			values, err := arr.Values()
			if err != nil {
				return nil, err
			}
			dbs := make([]database, 0, len(values))
			for _, v := range values {
				doc, _ := v.DocumentOK()
				name, _ := doc.Lookup("name").StringValueOK()
				size, _ := doc.Lookup("sizeOnDisk").AsInt64OK()
				dbs = append(dbs, database{Name: name, Size: size})
			}
			data, err := tools.JSON(dbs)
			if err != nil {
				return nil, err
			}
			return tools.Untrusted(fmt.Sprintf("Found %d databases:", len(dbs)), data), nil
		},
	})
}
