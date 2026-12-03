package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

// namespaceNotFound is MongoDB's NamespaceNotFound error code.
const namespaceNotFound = 26

type collectionIndexesArgs struct {
	tools.CollArgs
}

type index struct {
	Name string          `json:"name"`
	Key  json.RawMessage `json:"key"`
}

// CollectionIndexes returns the collection-indexes tool.
func CollectionIndexes(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[collectionIndexesArgs]{
		Name:          "collection-indexes",
		OperationType: tools.OperationMetadata,
		Description:   "Describe the indexes for a collection",
		Execute: func(ctx context.Context, a collectionIndexesArgs) (*mcp.CallToolResult, error) {
			docs, err := m.Cursor(ctx, a.Database, bson.D{{Key: "listIndexes", Value: a.Collection}, {Key: "cursor", Value: bson.D{}}})
			if notFound(err) {
				return tools.ErrorText("The indexes for the requested namespace cannot be determined because the collection does not exist."), nil
			}
			if err != nil {
				return nil, err
			}
			indexes := make([]index, len(docs))
			for i, d := range docs {
				name, _ := d.Lookup("name").StringValueOK()
				doc, _ := d.Lookup("key").DocumentOK()
				key, err := tools.ExtJSON(doc)
				if err != nil {
					return nil, err
				}
				indexes[i] = index{Name: name, Key: key}
			}
			data, err := tools.JSON(indexes)
			if err != nil {
				return nil, err
			}
			return tools.Untrusted(fmt.Sprintf("Found %d classic indexes in the requested collection:", len(indexes)), data), nil
		},
	})
}

// notFound reports whether err is MongoDB's NamespaceNotFound.
func notFound(err error) bool {
	var cerr mongo.CommandError
	return errors.As(err, &cerr) && cerr.HasErrorCode(namespaceNotFound)
}
