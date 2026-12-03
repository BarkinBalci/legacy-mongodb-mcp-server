//go:build integration

// Package support starts MongoDB containers and calls the server's tools for
// the integration tests.
package support

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Version is a MongoDB image the suite runs against.
type Version struct {
	Name     string
	Image    string
	Platform string
}

// Versions are the last patch of every minor release from 3.2 to 4.4. The
// 3.2 image is amd64 only.
var Versions = []Version{
	{Name: "3.2", Image: "mongo:3.2.21", Platform: "linux/amd64"},
	{Name: "3.4", Image: "mongo:3.4.24"},
	{Name: "3.6", Image: "mongo:3.6.23"},
	{Name: "4.0", Image: "mongo:4.0.28"},
	{Name: "4.2", Image: "mongo:4.2.24"},
	{Name: "4.4", Image: "mongo:4.4.30"},
}

// StartMongo starts a standalone mongod and returns its connection string and
// a client for seeding and inspecting it. Both are cleaned up with t.
func StartMongo(t *testing.T, v Version) (string, *mongo.Client) {
	t.Helper()
	ctx := t.Context()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:         v.Image,
			ImagePlatform: v.Platform,
			ExposedPorts:  []string{"27017/tcp"},
			// 4.4 logs "Waiting for connections", older versions "waiting for connections".
			WaitingFor: wait.ForLog("aiting for connections").WithStartupTimeout(3 * time.Minute),
		},
		Started: true,
	})
	testcontainers.CleanupContainer(t, c)
	require.NoError(t, err)

	endpoint, err := c.PortEndpoint(ctx, "27017/tcp", "")
	require.NoError(t, err)
	uri := fmt.Sprintf("mongodb://%s/", endpoint)

	client, err := mongo.NewClient(options.Client().ApplyURI(uri))
	require.NoError(t, err)
	require.NoError(t, client.Connect(ctx))
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	return uri, client
}
