// Package read holds the tools that read documents, as upstream's tools/read.
package read

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

type findArgs struct {
	tools.CollArgs
	Filter             tools.EJSON `json:"filter,omitempty" jsonschema:"The query filter, matching the syntax of the query argument of db.collection.find()"`
	Projection         tools.EJSON `json:"projection,omitempty" jsonschema:"The projection, matching the syntax of the projection argument of db.collection.find()"`
	Limit              *int        `json:"limit,omitempty" jsonschema:"The maximum number of documents to return. Defaults to 10."`
	Sort               tools.EJSON `json:"sort,omitempty" jsonschema:"A document, describing the sort order, matching the syntax of the sort argument of cursor.sort(). The keys of the object are the fields to sort on, while the values are the sort directions (1 for ascending, -1 for descending)."`
	ResponseBytesLimit *int        `json:"responseBytesLimit,omitempty" jsonschema:"The maximum number of bytes to return in the response. Defaults to 1048576. This value is capped by the server's configured maximum and cannot be exceeded."`
}

// Find returns the find tool.
func Find(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[findArgs]{
		Name:          "find",
		OperationType: tools.OperationRead,
		Description:   "Run a find query against a MongoDB collection",
		Execute: func(ctx context.Context, a findArgs) (*mcp.CallToolResult, error) {
			filter, err := a.Filter.Document("filter")
			if err != nil {
				return nil, err
			}
			projection, err := a.Projection.Document("projection")
			if err != nil {
				return nil, err
			}
			sort, err := a.Sort.Sort()
			if err != nil {
				return nil, err
			}
			if err := m.CheckQuery(filter, projection); err != nil {
				return nil, err
			}
			limit, limitCapped := m.DocumentLimit(a.Limit)
			maxBytes, bytesCapped := m.BytesLimit(a.ResponseBytesLimit)

			cmd := bson.D{{Key: "find", Value: a.Collection}, {Key: "filter", Value: filter}}
			opts := options.Find().SetMaxTime(m.MaxTime())
			if len(projection) > 0 {
				cmd = append(cmd, bson.E{Key: "projection", Value: projection})
				opts.SetProjection(projection)
			}
			if len(sort) > 0 {
				cmd = append(cmd, bson.E{Key: "sort", Value: sort})
				opts.SetSort(sort)
			}
			if limit > 0 {
				cmd = append(cmd, bson.E{Key: "limit", Value: limit})
				opts.SetLimit(limit).SetBatchSize(int32(min(limit, math.MaxInt32)))
			}
			if err := m.CheckIndex(ctx, a.Database, a.Collection, "find", cmd); err != nil {
				return nil, err
			}

			coll := m.Collection(a.Database, a.Collection)
			counted := make(chan string, 1)
			go func() {
				n, err := coll.CountDocuments(ctx, filter, options.Count().SetMaxTime(m.CountMaxTime()))
				if err != nil {
					counted <- "indeterminable number of"
					return
				}
				counted <- strconv.FormatInt(n, 10)
			}()
			cur, err := coll.Find(ctx, filter, opts)
			if err != nil {
				<-counted
				return nil, err
			}
			docs, stoppedByBytes, err := tools.CollectUntilMaxBytes(ctx, cur, maxBytes)
			_ = cur.Close(context.WithoutCancel(ctx))
			count := <-counted
			if err != nil {
				return nil, err
			}

			var applied []string
			if limitCapped {
				applied = append(applied, "the server's configured maximum number of documents")
			}
			if stoppedByBytes && bytesCapped {
				applied = append(applied, "the server's configured maximum response size")
			} else if stoppedByBytes {
				applied = append(applied, "the responseBytesLimit parameter")
			}
			text := fmt.Sprintf("Query on collection %q resulted in %s documents. Returning %d documents", a.Collection, count, len(docs))
			if len(applied) > 0 {
				text += " while respecting the applied limits of " + strings.Join(applied, ", ")
			}
			text += "."
			if len(docs) == 0 {
				return tools.Text(text), nil
			}
			data, err := tools.DocsJSON(docs)
			if err != nil {
				return nil, err
			}
			return tools.Untrusted(text, data), nil
		},
	})
}
