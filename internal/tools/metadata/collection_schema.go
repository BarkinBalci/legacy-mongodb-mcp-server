package metadata

import (
	"context"
	"fmt"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsontype"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

const (
	defaultSampleSize = 50
	maxSampleSize     = 50000
)

type collectionSchemaArgs struct {
	tools.CollArgs
	SampleSize         *int `json:"sampleSize,omitempty" jsonschema:"Number of documents to sample for schema inference. Defaults to 50."`
	ResponseBytesLimit *int `json:"responseBytesLimit,omitempty" jsonschema:"The maximum number of bytes of sampled documents to read. Defaults to 1048576. This value is capped by the server's configured maximum and cannot be exceeded."`
}

// CollectionSchema returns the collection-schema tool. It samples with
// $sample and describes the result in mongodb-schema's simplified format.
func CollectionSchema(m *tools.MongoDB) tools.Tool {
	return tools.New(tools.Def[collectionSchemaArgs]{
		Name:          "collection-schema",
		OperationType: tools.OperationMetadata,
		Description:   "Describe the schema for a collection",
		Execute: func(ctx context.Context, a collectionSchemaArgs) (*mcp.CallToolResult, error) {
			size := defaultSampleSize
			if a.SampleSize != nil && *a.SampleSize > 0 {
				size = min(*a.SampleSize, maxSampleSize)
			}
			maxBytes, _ := m.BytesLimit(a.ResponseBytesLimit)
			pipeline := bson.A{bson.D{{Key: "$sample", Value: bson.D{{Key: "size", Value: size}}}}}
			cur, err := m.Collection(a.Database, a.Collection).Aggregate(ctx, pipeline, options.Aggregate().SetMaxTime(m.MaxTime()))
			if err != nil {
				return nil, err
			}
			docs, _, err := tools.CollectUntilMaxBytes(ctx, cur, maxBytes)
			_ = cur.Close(context.WithoutCancel(ctx))
			if err != nil {
				return nil, err
			}
			schema := fields{}
			for _, d := range docs {
				schema.addDocument(d)
			}
			schema.sortTypes()
			if len(schema) == 0 {
				return tools.Text("Could not deduce the schema for the requested namespace. This may be because it doesn't exist or is empty."), nil
			}
			data, err := tools.JSON(struct {
				Database   string `json:"database"`
				Collection string `json:"collection"`
				Schema     fields `json:"schema"`
			}{a.Database, a.Collection, schema})
			if err != nil {
				return nil, err
			}
			return tools.Untrusted(fmt.Sprintf("Found %d fields in the sampled schema. Note that this schema is inferred from a sample and may not represent the full schema of the collection.", len(schema)), data), nil
		},
	})
}

type fields map[string]*field

type field struct {
	Types []*fieldType `json:"types"`
}

type fieldType struct {
	count    int
	BSONType string       `json:"bsonType"`
	Fields   fields       `json:"fields,omitempty"`
	Types    []*fieldType `json:"types,omitempty"`
}

func (f fields) addDocument(doc bson.Raw) {
	elems, _ := doc.Elements()
	for _, e := range elems {
		fl := f[e.Key()]
		if fl == nil {
			fl = &field{}
			f[e.Key()] = fl
		}
		fl.Types = addType(fl.Types, e.Value())
	}
}

// addType records v's type in types, descending into documents and arrays.
func addType(types []*fieldType, v bson.RawValue) []*fieldType {
	name := typeName(v.Type)
	var t *fieldType
	for _, existing := range types {
		if existing.BSONType == name {
			t = existing
		}
	}
	if t == nil {
		t = &fieldType{BSONType: name}
		types = append(types, t)
	}
	t.count++
	switch v.Type {
	case bsontype.EmbeddedDocument:
		if t.Fields == nil {
			t.Fields = fields{}
		}
		t.Fields.addDocument(v.Document())
	case bsontype.Array:
		values, _ := v.Array().Values()
		for _, el := range values {
			t.Types = addType(t.Types, el)
		}
	}
	return types
}

// sortTypes orders every types list by how often each type was seen, as
// mongodb-schema does.
func (f fields) sortTypes() {
	for _, fl := range f {
		sortTypes(fl.Types)
	}
}

func sortTypes(types []*fieldType) {
	slices.SortStableFunc(types, func(a, b *fieldType) int { return b.count - a.count })
	for _, t := range types {
		t.Fields.sortTypes()
		sortTypes(t.Types)
	}
}

func typeName(t bsontype.Type) string {
	switch t {
	case bsontype.Double, bsontype.Int32:
		return "Number"
	case bsontype.String:
		return "String"
	case bsontype.EmbeddedDocument:
		return "Document"
	case bsontype.Array:
		return "Array"
	case bsontype.Binary:
		return "Binary"
	case bsontype.Undefined:
		return "Undefined"
	case bsontype.ObjectID:
		return "ObjectId"
	case bsontype.Boolean:
		return "Boolean"
	case bsontype.DateTime:
		return "Date"
	case bsontype.Null:
		return "Null"
	case bsontype.Regex:
		return "RegExp"
	case bsontype.DBPointer:
		return "DBPointer"
	case bsontype.JavaScript:
		return "Code"
	case bsontype.CodeWithScope:
		return "CodeWScope"
	case bsontype.Symbol:
		return "Symbol"
	case bsontype.Timestamp:
		return "Timestamp"
	case bsontype.Int64:
		return "Long"
	case bsontype.Decimal128:
		return "Decimal128"
	case bsontype.MinKey:
		return "MinKey"
	case bsontype.MaxKey:
		return "MaxKey"
	default:
		return t.String()
	}
}
