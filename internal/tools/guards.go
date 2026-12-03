package tools

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// CheckQuery rejects what a find or count must not run: server-side
// JavaScript, unless the configuration allows it, and aggregation expressions,
// whose memory use maxTimeMS doesn't bound.
func (m *MongoDB) CheckQuery(filter, projection bson.D) error {
	if m.cfg.DisableServerSideJS {
		if op := findKey(bson.A{filter, projection}, "$where", "$function", "$accumulator"); op != "" {
			return &Error{Code: ErrForbiddenServerSideJS, Message: fmt.Sprintf(
				"The use of server-side JavaScript operators (such as $where, $function, $accumulator) is disabled. "+
					"The %q operator is not allowed. To enable it, set the \"disableServerSideJs\" configuration option to false.", op)}
		}
	}
	if findKey(bson.A{filter, projection}, "$expr") != "" {
		return invalidArgument(`The "$expr" operator is not allowed.`)
	}
	for _, e := range projection {
		if !plainProjection(e.Value) {
			return invalidArgument("projection values must be 0, 1, true, false or a $slice, $elemMatch or $meta document; %q is not", e.Key)
		}
	}
	return nil
}

// findKey returns the first of keys used at any depth of v.
func findKey(v any, keys ...string) string {
	switch v := v.(type) {
	case primitive.D:
		for _, e := range v {
			if slices.Contains(keys, e.Key) {
				return e.Key
			}
			if k := findKey(e.Value, keys...); k != "" {
				return k
			}
		}
	case primitive.A:
		for _, e := range v {
			if k := findKey(e, keys...); k != "" {
				return k
			}
		}
	}
	return ""
}

func plainProjection(v any) bool {
	switch v := v.(type) {
	case int32, int64, float64, bool:
		return true
	case primitive.D:
		return len(v) == 1 && slices.Contains([]string{"$slice", "$elemMatch", "$meta"}, v[0].Key)
	}
	return false
}

// indexStages are the plan stages that count as using an index, as upstream.
var indexStages = map[string]bool{
	"IXSCAN":                   true,
	"COUNT_SCAN":               true,
	"EXPRESS_IXSCAN":           true,
	"EXPRESS_CLUSTERED_IXSCAN": true,
	"EXPRESS_UPDATE":           true,
	"EXPRESS_DELETE":           true,
	"IDHACK":                   true,
}

// CheckIndex refuses a find or count whose winning plan doesn't use an index,
// when MDB_MCP_INDEX_CHECK is on. As upstream, the query runs if the explain
// itself fails.
func (m *MongoDB) CheckIndex(ctx context.Context, db, coll, op string, cmd bson.D) error {
	if !m.cfg.IndexCheck {
		return nil
	}
	res, err := m.Command(ctx, db, bson.D{{Key: "explain", Value: cmd}, {Key: "verbosity", Value: "queryPlanner"}})
	if err != nil {
		m.logger.LogAttrs(ctx, slog.LevelWarn, "index check skipped: explain failed", slog.String("database", db), slog.String("collection", coll))
		return nil //nolint:nilerr // fails open, as upstream
	}
	if usesIndex(res) {
		return nil
	}
	return &Error{Code: ErrForbiddenCollscan, Message: fmt.Sprintf(
		"Index check failed: The %s operation on \"%s.%s\" performs a collection scan (COLLSCAN) instead of using an index. "+
			"Consider adding an index for better performance. Use 'explain' tool for query plan analysis or "+
			"'collection-indexes' to view existing indexes. To disable this check, set MDB_MCP_INDEX_CHECK to false.",
		op, db, coll)}
}

// usesIndex walks the winning plan's inputStage chain for an index stage.
func usesIndex(explain bson.Raw) bool {
	plan, ok := explain.Lookup("queryPlanner", "winningPlan").DocumentOK()
	for ok {
		if stage, _ := plan.Lookup("stage").StringValueOK(); indexStages[stage] {
			return true
		}
		plan, ok = plan.Lookup("inputStage").DocumentOK()
	}
	return false
}
