//go:build integration

package test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/test/fixtures"
	"github.com/BarkinBalci/legacy-mongodb-mcp-server/test/support"
)

var allTools = []string{
	"collection-indexes", "collection-schema", "collection-storage-size", "count", "db-stats",
	"estimated-count", "explain", "find", "list-collections", "list-databases",
}

// TestTools runs every case against every version in support.Versions, one
// container per version, versions in parallel.
func TestTools(t *testing.T) {
	for _, v := range support.Versions {
		t.Run(v.Name, func(t *testing.T) {
			t.Parallel()
			uri, admin := support.StartMongo(t, v)
			fixtures.SeedShop(t, admin)
			cfg := support.Config(t, uri)
			cs := support.Connect(t, cfg)

			t.Run("ListTools", func(t *testing.T) {
				res, err := cs.ListTools(t.Context(), nil)
				require.NoError(t, err)
				var names []string
				for _, tool := range res.Tools {
					names = append(names, tool.Name)
					assert.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
					assert.False(t, *tool.Annotations.DestructiveHint, tool.Name)
					props := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
					assert.Contains(t, props, "connectionId", tool.Name)
				}
				slices.Sort(names)
				assert.Equal(t, allTools, names)
			})

			t.Run("DisabledTools", func(t *testing.T) {
				cfg := cfg
				cfg.DisabledTools = []string{"metadata", "count"}
				res, err := support.Connect(t, cfg).ListTools(t.Context(), nil)
				require.NoError(t, err)
				var names []string
				for _, tool := range res.Tools {
					names = append(names, tool.Name)
				}
				assert.ElementsMatch(t, []string{"find", "estimated-count"}, names)
			})

			t.Run("ListDatabases", func(t *testing.T) {
				r := support.Call(t, cs, "list-databases", map[string]any{"connectionId": "ignored"})
				require.False(t, r.IsError, r.Text)
				var dbs []struct{ Name string }
				r.JSON(t, &dbs)
				assert.Contains(t, dbs, struct{ Name string }{"shop"})
			})

			t.Run("ListCollections", func(t *testing.T) {
				r := support.Call(t, cs, "list-collections", map[string]any{"database": "shop"})
				require.False(t, r.IsError, r.Text)
				var got struct {
					Database    string
					Collections []struct{ Name string }
				}
				r.JSON(t, &got)
				assert.Equal(t, "shop", got.Database)
				assert.Subset(t, got.Collections, []struct{ Name string }{{"blobs"}, {"events"}, {"orders"}})

				r = support.Call(t, cs, "list-collections", map[string]any{"database": "nosuchdb"})
				assert.Equal(t, "Found 0 collections for the requested database.", r.Text)
			})

			t.Run("CollectionIndexes", func(t *testing.T) {
				r := support.Call(t, cs, "collection-indexes", map[string]any{"database": "shop", "collection": "orders"})
				require.False(t, r.IsError, r.Text)
				assert.Equal(t, "Found 2 classic indexes in the requested collection:", r.Text)
				assert.JSONEq(t, `[{"name":"_id_","key":{"_id":1}},{"name":"status_1","key":{"status":1}}]`, r.Data)

				r = support.Call(t, cs, "collection-indexes", map[string]any{"database": "shop", "collection": "nope"})
				assert.True(t, r.IsError)
				assert.Equal(t, "The indexes for the requested namespace cannot be determined because the collection does not exist.", r.Text)
			})

			t.Run("CollectionSchema", func(t *testing.T) {
				r := support.Call(t, cs, "collection-schema", map[string]any{"database": "shop", "collection": "orders"})
				require.False(t, r.IsError, r.Text)
				assert.Contains(t, r.Text, "Found 5 fields in the sampled schema.")
				var got struct {
					Schema map[string]struct {
						Types []struct {
							BSONType string
							Types    []struct{ BSONType string }
						}
					}
				}
				r.JSON(t, &got)
				assert.Equal(t, "String", got.Schema["status"].Types[0].BSONType)
				assert.Equal(t, "Date", got.Schema["createdAt"].Types[0].BSONType)
				assert.Equal(t, "Array", got.Schema["items"].Types[0].BSONType)
				assert.Equal(t, "Document", got.Schema["items"].Types[0].Types[0].BSONType)

				r = support.Call(t, cs, "collection-schema", map[string]any{"database": "shop", "collection": "nope"})
				assert.False(t, r.IsError)
				assert.Contains(t, r.Text, "Could not deduce the schema")
			})

			t.Run("Find", func(t *testing.T) {
				cases := []struct {
					name     string
					args     map[string]any
					text     string
					wantDocs string
				}{
					{
						name:     "projection and sort on an index",
						args:     map[string]any{"filter": map[string]any{"n": map[string]any{"$gte": 10}}, "projection": map[string]any{"_id": 0, "n": 1}, "sort": map[string]any{"n": -1}, "limit": 3},
						text:     `Query on collection "events" resulted in 990 documents. Returning 3 documents.`,
						wantDocs: `[{"n":999},{"n":998},{"n":997}]`,
					},
					{
						name:     "sort direction as a string",
						args:     map[string]any{"filter": map[string]any{"n": map[string]any{"$lt": 2}}, "projection": map[string]any{"_id": 0, "n": 1}, "sort": map[string]any{"n": "desc"}},
						text:     `Query on collection "events" resulted in 2 documents. Returning 2 documents.`,
						wantDocs: `[{"n":1},{"n":0}]`,
					},
					{
						name: "default limit",
						args: map[string]any{},
						text: `Query on collection "events" resulted in 1000 documents. Returning 10 documents.`,
					},
					{
						name: "limit capped by the configured maximum",
						args: map[string]any{"limit": 5000},
						text: `Query on collection "events" resulted in 1000 documents. Returning 100 documents while respecting the applied limits of the server's configured maximum number of documents.`,
					},
					{
						name: "no match",
						args: map[string]any{"filter": map[string]any{"n": -1}},
						text: `Query on collection "events" resulted in 0 documents. Returning 0 documents.`,
					},
				}
				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						tc.args["database"], tc.args["collection"] = "shop", "events"
						r := support.Call(t, cs, "find", tc.args)
						require.False(t, r.IsError, r.Text)
						assert.Equal(t, tc.text, r.Text)
						if tc.wantDocs != "" {
							assert.JSONEq(t, tc.wantDocs, r.Data)
						}
					})
				}
			})

			t.Run("FindExtendedJSON", func(t *testing.T) {
				var order bson.M
				require.NoError(t, admin.Database("shop").Collection("orders").FindOne(t.Context(), bson.M{"status": "new"}).Decode(&order))
				id := order["_id"].(interface{ Hex() string }).Hex()

				r := support.Call(t, cs, "find", map[string]any{"database": "shop", "collection": "orders",
					"filter": map[string]any{"_id": map[string]any{"$oid": id}}, "projection": map[string]any{"status": 1}})
				require.False(t, r.IsError, r.Text)
				assert.JSONEq(t, `[{"_id":{"$oid":"`+id+`"},"status":"new"}]`, r.Data)

				r = support.Call(t, cs, "find", map[string]any{"database": "shop", "collection": "orders",
					"filter": map[string]any{"createdAt": map[string]any{"$gt": map[string]any{"$date": "2026-01-02T04:30:00Z"}}}})
				require.False(t, r.IsError, r.Text)
				assert.Contains(t, r.Text, "resulted in 2 documents")
			})

			t.Run("FindStopsAtResponseBytesLimit", func(t *testing.T) {
				r := support.Call(t, cs, "find", map[string]any{"database": "shop", "collection": "blobs"})
				require.False(t, r.IsError, r.Text)
				assert.Equal(t, `Query on collection "blobs" resulted in 3 documents. Returning 1 documents while respecting the applied limits of the responseBytesLimit parameter.`, r.Text)
			})

			t.Run("FindKeepsSortOrder", func(t *testing.T) {
				r := support.Call(t, cs, "find", json.RawMessage(`{"database":"shop","collection":"orders",
					"sort":{"total":-1,"status":1},"projection":{"_id":0,"total":1}}`))
				require.False(t, r.IsError, r.Text)
				assert.JSONEq(t, `[{"total":30},{"total":20},{"total":10},{"total":0}]`, r.Data)
			})

			t.Run("Count", func(t *testing.T) {
				cases := []struct {
					collection string
					query      any
					text       string
				}{
					{"orders", map[string]any{"status": "paid"}, `Found 2 documents in the collection "orders" that matched the query.`},
					{"events", map[string]any{"n": map[string]any{"$in": []int{1, 2, 3}}}, `Found 3 documents in the collection "events" that matched the query.`},
					{"events", nil, `Found 1000 documents in the collection "events".`},
					{"events", map[string]any{}, `Found 1000 documents in the collection "events" that matched the query.`},
				}
				for _, tc := range cases {
					args := map[string]any{"database": "shop", "collection": tc.collection}
					if tc.query != nil {
						args["query"] = tc.query
					}
					r := support.Call(t, cs, "count", args)
					require.False(t, r.IsError, r.Text)
					assert.Equal(t, tc.text, r.Text)
				}
			})

			t.Run("EstimatedCount", func(t *testing.T) {
				r := support.Call(t, cs, "estimated-count", map[string]any{"database": "shop", "collection": "events"})
				require.False(t, r.IsError, r.Text)
				assert.Equal(t, `Found an estimated 1000 documents in the collection "events".`, r.Text)
			})

			t.Run("DBStats", func(t *testing.T) {
				r := support.Call(t, cs, "db-stats", map[string]any{"database": "shop"})
				require.False(t, r.IsError, r.Text)
				var got struct {
					Database string
					Stats    struct{ Collections int }
				}
				r.JSON(t, &got)
				assert.Equal(t, "shop", got.Database)
				assert.GreaterOrEqual(t, got.Stats.Collections, 3)
			})

			t.Run("CollectionStorageSize", func(t *testing.T) {
				r := support.Call(t, cs, "collection-storage-size", map[string]any{"database": "shop", "collection": "blobs"})
				require.False(t, r.IsError, r.Text)
				assert.Regexp(t, "^The size of the requested namespace is `1\\.\\d\\d MB`$", r.Text)

				r = support.Call(t, cs, "collection-storage-size", map[string]any{"database": "shop", "collection": "nope"})
				assert.True(t, r.IsError)
				assert.Equal(t, "The size of the requested namespace cannot be determined because the collection does not exist.", r.Text)
			})

			t.Run("Explain", func(t *testing.T) {
				for _, method := range []map[string]any{
					{"name": "find", "arguments": map[string]any{"filter": map[string]any{"n": 5}}},
					{"name": "count", "arguments": map[string]any{"query": map[string]any{"n": 5}}},
				} {
					args := map[string]any{"database": "shop", "collection": "events", "method": []any{method}}
					r := support.Call(t, cs, "explain", args)
					require.False(t, r.IsError, r.Text)
					assert.Contains(t, r.Text, "`"+method["name"].(string)+"` operation")
					assert.Regexp(t, `"stage":"(IXSCAN|COUNT_SCAN)"`, r.Data)

					args["verbosity"] = "executionStats"
					r = support.Call(t, cs, "explain", args)
					if v.Name == "3.2" {
						assert.True(t, r.IsError)
						assert.Contains(t, r.Text, "needs MongoDB 3.4 or later")
						continue
					}
					require.False(t, r.IsError, r.Text)
					assert.Contains(t, r.Data, `"executionStats"`)
				}
			})

			t.Run("RejectsServerSideJS", func(t *testing.T) {
				for _, args := range []map[string]any{
					{"tool": "find", "filter": map[string]any{"$where": "sleep(1000) || true"}},
					{"tool": "find", "filter": map[string]any{"$and": []any{map[string]any{"$where": "true"}}}},
					{"tool": "count", "query": map[string]any{"$where": "true"}},
					{"tool": "explain", "method": []any{map[string]any{"name": "find", "arguments": map[string]any{"filter": map[string]any{"$where": "true"}}}}},
				} {
					tool := args["tool"].(string)
					delete(args, "tool")
					args["database"], args["collection"] = "shop", "orders"
					r := support.Call(t, cs, tool, args)
					assert.True(t, r.IsError, tool)
					assert.Contains(t, r.Text, `The "$where" operator is not allowed.`, tool)
				}
			})

			t.Run("RejectsInvalidArguments", func(t *testing.T) {
				for _, args := range []map[string]any{
					{"filter": map[string]any{"_id": map[string]any{"$oid": "nope"}}},
					{"filter": map[string]any{"$expr": map[string]any{"$gt": []any{"$n", 1}}}},
					{"filter": map[string]any{"$or": []any{map[string]any{"$expr": true}}}},
					{"projection": map[string]any{"x": map[string]any{"$range": []any{0, 10}}}},
					{"projection": map[string]any{"x": "$n"}},
					{"sort": map[string]any{"n": 2}},
					{"unknown": 1},
				} {
					args["database"], args["collection"] = "shop", "events"
					assert.True(t, support.Call(t, cs, "find", args).IsError, args)
				}
			})

			t.Run("IndexCheck", func(t *testing.T) {
				cfg := cfg
				cfg.IndexCheck = true
				cs := support.Connect(t, cfg)
				refused := `Index check failed: The %s operation on "shop.events" performs a collection scan (COLLSCAN) instead of using an index.`
				for _, tc := range []struct {
					tool, arg string
					value     map[string]any
					refused   bool
				}{
					{"find", "filter", map[string]any{"kind": 3}, true},
					{"find", "filter", map[string]any{"n": map[string]any{"$gt": 10}, "kind": 3}, false},
					{"count", "query", map[string]any{"kind": 3}, true},
					{"count", "query", map[string]any{"n": 3}, false},
				} {
					r := support.Call(t, cs, tc.tool, map[string]any{"database": "shop", "collection": "events", tc.arg: tc.value})
					assert.Equal(t, tc.refused, r.IsError, r.Text)
					if tc.refused {
						assert.Contains(t, r.Text, fmt.Sprintf(refused, tc.tool))
					}
				}
			})

			t.Run("NoWrites", func(t *testing.T) {
				before := opcounters(t, admin)
				for _, call := range []struct {
					tool string
					args map[string]any
				}{
					{"list-databases", map[string]any{}},
					{"list-collections", map[string]any{"database": "shop"}},
					{"collection-indexes", map[string]any{"database": "shop", "collection": "events"}},
					{"collection-schema", map[string]any{"database": "shop", "collection": "events"}},
					{"collection-storage-size", map[string]any{"database": "shop", "collection": "events"}},
					{"db-stats", map[string]any{"database": "shop"}},
					{"explain", map[string]any{"database": "shop", "collection": "events", "method": []any{map[string]any{"name": "find", "arguments": map[string]any{}}}}},
					{"find", map[string]any{"database": "shop", "collection": "events", "filter": map[string]any{"n": 1}}},
					{"count", map[string]any{"database": "shop", "collection": "events", "query": map[string]any{"n": 1}}},
					{"estimated-count", map[string]any{"database": "shop", "collection": "events"}},
				} {
					require.False(t, support.Call(t, cs, call.tool, call.args).IsError, call.tool)
				}
				after := opcounters(t, admin)
				for _, op := range []string{"insert", "update", "delete"} {
					assert.Equal(t, before[op], after[op], op)
				}
			})

			// Runs last: the profiler writes to system.profile.
			t.Run("MaxTimeMS", func(t *testing.T) {
				shop := admin.Database("shop")
				require.NoError(t, shop.RunCommand(t.Context(), bson.D{{Key: "profile", Value: 2}}).Err())
				for _, call := range []struct {
					tool string
					args map[string]any
				}{
					{"list-collections", map[string]any{"database": "shop"}},
					{"collection-indexes", map[string]any{"database": "shop", "collection": "events"}},
					{"collection-schema", map[string]any{"database": "shop", "collection": "events"}},
					{"collection-storage-size", map[string]any{"database": "shop", "collection": "events"}},
					{"db-stats", map[string]any{"database": "shop"}},
					{"explain", map[string]any{"database": "shop", "collection": "events", "method": []any{map[string]any{"name": "count", "arguments": map[string]any{}}}}},
					{"find", map[string]any{"database": "shop", "collection": "events", "filter": map[string]any{"n": 1}}},
					{"count", map[string]any{"database": "shop", "collection": "events", "query": map[string]any{"n": 1}}},
					{"estimated-count", map[string]any{"database": "shop", "collection": "events"}},
				} {
					require.False(t, support.Call(t, cs, call.tool, call.args).IsError, call.tool)
				}
				require.NoError(t, shop.RunCommand(t.Context(), bson.D{{Key: "profile", Value: 0}}).Err())

				// 3.2 doesn't record appName, but only the tools ran while profiling.
				cur, err := shop.Collection("system.profile").Find(t.Context(), bson.D{})
				require.NoError(t, err)
				var entries []bson.M
				require.NoError(t, cur.All(t.Context(), &entries))
				seen := map[string]bool{}
				for _, e := range entries {
					cmd, _ := e["command"].(bson.M)
					if cmd == nil {
						cmd, _ = e["query"].(bson.M) // 3.2 records find as a query
					}
					for _, name := range []string{"find", "count", "aggregate", "listCollections", "listIndexes", "collStats", "dbStats", "dbstats", "explain"} {
						if _, ok := cmd[name]; ok {
							seen[name] = true
							assert.Contains(t, cmd, "maxTimeMS", "%s: %v", name, cmd)
						}
					}
				}
				assert.Subset(t, keys(seen), []string{"find", "aggregate", "count", "listIndexes", "collStats", "explain"})
			})
		})
	}
}

func keys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// opcounters returns serverStatus.opcounters.
func opcounters(t *testing.T, client *mongo.Client) map[string]int64 {
	t.Helper()
	var status struct {
		Opcounters map[string]int64 `bson:"opcounters"`
	}
	require.NoError(t, client.Database("admin").RunCommand(t.Context(), bson.D{{Key: "serverStatus", Value: 1}}).Decode(&status))
	return status.Opcounters
}
