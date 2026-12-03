//go:build integration

// Package fixtures seeds the data the integration tests read.
package fixtures

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// Sizes of the seeded collections.
const (
	Events    = 1000
	BlobBytes = 600 * 1024
)

// OrderTime is the createdAt of every order.
var OrderTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// SeedShop fills database "shop":
//   - orders: 4 documents, statuses new, paid, paid, shipped; index on status
//   - events: Events documents {n: i, kind: i % 7}; index on n
//   - blobs: 3 documents of BlobBytes each
func SeedShop(t *testing.T, client *mongo.Client) {
	t.Helper()
	ctx := t.Context()
	db := client.Database("shop")

	var orders []any
	for i, s := range []string{"new", "paid", "paid", "shipped"} {
		orders = append(orders, bson.D{
			{Key: "status", Value: s},
			{Key: "total", Value: i * 10},
			{Key: "items", Value: bson.A{bson.D{{Key: "sku", Value: "s" + string(rune('0'+i))}}}},
			{Key: "createdAt", Value: OrderTime.Add(time.Duration(i) * time.Hour)},
		})
	}
	_, err := db.Collection("orders").InsertMany(ctx, orders)
	require.NoError(t, err)
	_, err = db.Collection("orders").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "status", Value: 1}}})
	require.NoError(t, err)

	events := make([]any, Events)
	for i := range events {
		events[i] = bson.D{{Key: "n", Value: i}, {Key: "kind", Value: i % 7}}
	}
	_, err = db.Collection("events").InsertMany(ctx, events)
	require.NoError(t, err)
	_, err = db.Collection("events").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "n", Value: 1}}})
	require.NoError(t, err)

	blob := strings.Repeat("x", BlobBytes)
	_, err = db.Collection("blobs").InsertMany(ctx, []any{bson.D{{Key: "b", Value: blob}}, bson.D{{Key: "b", Value: blob}}, bson.D{{Key: "b", Value: blob}}})
	require.NoError(t, err)
}
