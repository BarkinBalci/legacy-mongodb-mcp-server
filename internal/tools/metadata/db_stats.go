package metadata

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

type dbStatsArgs struct {
	tools.DBArgs
}

// DBStats returns the db-stats tool.
func DBStats(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[dbStatsArgs]{
		Name:          "db-stats",
		OperationType: tools.OperationMetadata,
		Description:   "Returns statistics that reflect the use state of a single database",
		Execute: func(ctx context.Context, a dbStatsArgs) (*mcp.CallToolResult, error) {
			res, err := m.Command(ctx, a.Database, bson.D{{Key: "dbStats", Value: 1}, {Key: "scale", Value: 1}})
			if err != nil {
				return nil, err
			}
			stats, err := tools.ExtJSON(res)
			if err != nil {
				return nil, err
			}
			data, err := tools.JSON(struct {
				Database string          `json:"database"`
				Stats    json.RawMessage `json:"stats"`
			}{a.Database, stats})
			if err != nil {
				return nil, err
			}
			return tools.Untrusted("Statistics for database:", data), nil
		},
	})
}
