package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

var (
	explainMethods     = []any{"find", "count"}
	explainVerbosities = []any{"queryPlanner", "executionStats", "allPlansExecution"}
)

type explainArgs struct {
	tools.CollArgs
	Method    []explainMethod `json:"method" jsonschema:"The method and its arguments to run"`
	Verbosity string          `json:"verbosity,omitempty" jsonschema:"The verbosity of the explain plan, defaults to queryPlanner. If the user wants to know how fast is a query in execution time, use executionStats. It supports all verbosities as defined in the MongoDB Driver."`
}

type explainMethod struct {
	Name      string           `json:"name"`
	Arguments explainArguments `json:"arguments"`
}

// explainArguments are find's filter, projection, limit and sort, or count's
// query.
type explainArguments struct {
	Filter     tools.EJSON `json:"filter,omitempty" jsonschema:"find: the query filter"`
	Projection tools.EJSON `json:"projection,omitempty" jsonschema:"find: the projection"`
	Limit      *int        `json:"limit,omitempty" jsonschema:"find: the maximum number of documents to return. Defaults to 10."`
	Sort       tools.EJSON `json:"sort,omitempty" jsonschema:"find: the sort order"`
	Query      tools.EJSON `json:"query,omitempty" jsonschema:"count: the query filter"`
}

// Explain returns the explain tool for find and count.
func Explain(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[explainArgs]{
		Name:          "explain",
		OperationType: tools.OperationMetadata,
		Description:   "Returns statistics describing the execution of the winning plan chosen by the query optimizer for the evaluated method",
		Schema: func(s *jsonschema.Schema) {
			method := s.Properties["method"]
			method.MinItems = new(1)
			method.Items.Properties["name"].Enum = explainMethods
			s.Properties["verbosity"].Enum = explainVerbosities
		},
		Execute: func(ctx context.Context, a explainArgs) (*mcp.CallToolResult, error) {
			if len(a.Method) == 0 {
				return nil, fmt.Errorf("no method provided. Expected one of the following: `find` or `count`")
			}
			verbosity := a.Verbosity
			if verbosity == "" {
				verbosity = "queryPlanner"
			}
			if !slices.Contains(explainVerbosities, any(verbosity)) {
				return nil, fmt.Errorf("unknown verbosity %q", verbosity)
			}
			if verbosity != "queryPlanner" {
				// MongoDB 3.2 runs an explained query without maxTimeMS.
				ok, err := m.AtLeast(ctx, 3, 4)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, fmt.Errorf("verbosity %q needs MongoDB 3.4 or later; use queryPlanner", verbosity)
				}
			}
			method := a.Method[0]
			cmd, err := explainCommand(m, a.Collection, method)
			if err != nil {
				return nil, err
			}
			res, err := m.Command(ctx, a.Database, bson.D{{Key: "explain", Value: cmd}, {Key: "verbosity", Value: verbosity}})
			if err != nil {
				return nil, err
			}
			plan, err := tools.ExtJSON(res)
			if err != nil {
				return nil, err
			}
			data, err := tools.JSON(struct {
				Database   string          `json:"database"`
				Collection string          `json:"collection"`
				Plan       json.RawMessage `json:"plan"`
			}{a.Database, a.Collection, plan})
			if err != nil {
				return nil, err
			}
			return tools.Untrusted(fmt.Sprintf("Here is some information about the winning plan chosen by the query optimizer for running the given `%s` operation on the requested namespace. "+
				"The execution plan was run with the following verbosity: %q. "+
				"This information can be used to understand how the query was executed and to optimize the query performance.", method.Name, verbosity), data), nil
		},
	})
}

func explainCommand(m *tools.MongoDB, coll string, method explainMethod) (bson.D, error) {
	args := method.Arguments
	switch method.Name {
	case "find":
		filter, err := args.Filter.Document("filter")
		if err != nil {
			return nil, err
		}
		projection, err := args.Projection.Document("projection")
		if err != nil {
			return nil, err
		}
		sort, err := args.Sort.Sort()
		if err != nil {
			return nil, err
		}
		if err := m.CheckQuery(filter, projection); err != nil {
			return nil, err
		}
		cmd := bson.D{{Key: "find", Value: coll}, {Key: "filter", Value: filter}}
		if len(projection) > 0 {
			cmd = append(cmd, bson.E{Key: "projection", Value: projection})
		}
		if len(sort) > 0 {
			cmd = append(cmd, bson.E{Key: "sort", Value: sort})
		}
		if limit, _ := m.DocumentLimit(args.Limit); limit > 0 {
			cmd = append(cmd, bson.E{Key: "limit", Value: limit})
		}
		return cmd, nil
	case "count":
		query, err := args.Query.Document("query")
		if err != nil {
			return nil, err
		}
		if err := m.CheckQuery(query, nil); err != nil {
			return nil, err
		}
		return bson.D{{Key: "count", Value: coll}, {Key: "query", Value: query}}, nil
	default:
		return nil, fmt.Errorf("unknown method %q. Expected one of the following: `find` or `count`", method.Name)
	}
}
