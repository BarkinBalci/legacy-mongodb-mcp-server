package tools

import (
	"bytes"

	"go.mongodb.org/mongo-driver/bson"
)

// EJSON is an object argument in MongoDB Extended JSON ($oid, $date, ...).
// It keeps the raw text so key order survives, which a sort depends on.
type EJSON []byte

// UnmarshalJSON keeps the raw text.
func (e *EJSON) UnmarshalJSON(b []byte) error {
	*e = append((*e)[:0], b...)
	return nil
}

// MarshalJSON returns the raw text.
func (e EJSON) MarshalJSON() ([]byte, error) {
	if len(e) == 0 {
		return []byte("null"), nil
	}
	return e, nil
}

// Given reports whether the argument was set to something other than null.
func (e EJSON) Given() bool {
	return len(e) > 0 && !bytes.Equal(e, []byte("null"))
}

// Document parses e into an ordered document. Absent or null is empty.
func (e EJSON) Document(name string) (bson.D, error) {
	if !e.Given() {
		return bson.D{}, nil
	}
	var d bson.D
	if err := bson.UnmarshalExtJSON(e, false, &d); err != nil {
		return nil, invalidArgument("%s is not a valid Extended JSON object: %v", name, err)
	}
	return d, nil
}

// Sort parses a sort argument. Directions may be 1, -1, "asc", "ascending",
// "desc", "descending" or a {$meta: ...} document.
func (e EJSON) Sort() (bson.D, error) {
	d, err := e.Document("sort")
	if err != nil {
		return nil, err
	}
	for i, el := range d {
		switch v := el.Value.(type) {
		case string:
			switch v {
			case "asc", "ascending":
				d[i].Value = 1
			case "desc", "descending":
				d[i].Value = -1
			default:
				return nil, invalidArgument("sort direction for %q must be 1, -1, asc or desc", el.Key)
			}
		case int32, int64, float64:
			if !isDirection(v) {
				return nil, invalidArgument("sort direction for %q must be 1, -1, asc or desc", el.Key)
			}
		case bson.D:
			if len(v) != 1 || v[0].Key != "$meta" {
				return nil, invalidArgument("sort direction for %q must be 1, -1, asc or desc", el.Key)
			}
		default:
			return nil, invalidArgument("sort direction for %q must be 1, -1, asc or desc", el.Key)
		}
	}
	return d, nil
}

// ConnArgs are the arguments every tool takes; connectionId is ignored.
type ConnArgs struct {
	ConnectionID string `json:"connectionId,omitempty" jsonschema:"Ignored. This server has one preconfigured connection."`
}

// DBArgs are the arguments of a database operation.
type DBArgs struct {
	ConnArgs
	Database string `json:"database" jsonschema:"Database name"`
}

func (a DBArgs) namespace() (string, string) { return a.Database, "" }

// CollArgs are the arguments of a collection operation.
type CollArgs struct {
	DBArgs
	Collection string `json:"collection" jsonschema:"Collection name"`
}

func (a CollArgs) namespace() (string, string) { return a.Database, a.Collection }

type namespaced interface{ namespace() (db, coll string) }

func isDirection(v any) bool {
	switch n := v.(type) {
	case int32:
		return n == 1 || n == -1
	case int64:
		return n == 1 || n == -1
	case float64:
		return n == 1 || n == -1
	}
	return false
}
