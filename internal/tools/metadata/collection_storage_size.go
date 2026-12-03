package metadata

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

type collectionStorageSizeArgs struct {
	tools.CollArgs
}

// CollectionStorageSize returns the collection-storage-size tool.
func CollectionStorageSize(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[collectionStorageSizeArgs]{
		Name:          "collection-storage-size",
		OperationType: tools.OperationMetadata,
		Description:   "Gets the size of the collection",
		Execute: func(ctx context.Context, a collectionStorageSizeArgs) (*mcp.CallToolResult, error) {
			found, err := m.Cursor(ctx, a.Database, bson.D{
				{Key: "listCollections", Value: 1},
				{Key: "filter", Value: bson.D{{Key: "name", Value: a.Collection}}},
				{Key: "cursor", Value: bson.D{}},
			})
			if err != nil {
				return nil, err
			}
			if len(found) == 0 {
				return tools.ErrorText("The size of the requested namespace cannot be determined because the collection does not exist."), nil
			}
			res, err := m.Command(ctx, a.Database, bson.D{{Key: "collStats", Value: a.Collection}})
			if err != nil {
				return nil, err
			}
			size, _ := res.Lookup("size").AsInt64OK()
			return tools.Text(fmt.Sprintf("The size of the requested namespace is `%s`", formatBytes(size))), nil
		},
	})
}

func formatBytes(n int64) string {
	units := []string{"bytes", "KB", "MB", "GB"}
	v := float64(n)
	i := 0
	for v > 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.2f %s", v, units[i])
}
