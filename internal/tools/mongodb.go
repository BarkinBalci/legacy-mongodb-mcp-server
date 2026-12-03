package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readconcern"
	"go.mongodb.org/mongo-driver/mongo/readpref"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/config"
)

// Defaults for tool arguments, as upstream.
const (
	DefaultLimit              = 10
	DefaultResponseBytesLimit = 1024 * 1024
)

// readCommands are the only commands Command and Cursor run.
var readCommands = map[string]bool{
	"buildInfo":       true,
	"listDatabases":   true,
	"listCollections": true,
	"listIndexes":     true,
	"count":           true,
	"explain":         true,
	"dbStats":         true,
	"collStats":       true,
}

// MongoDB is the connection every tool reads through. It is the only place
// that runs database commands.
type MongoDB struct {
	client   *mongo.Client
	readPref *readpref.ReadPref
	cfg      config.Config
	logger   *slog.Logger
}

// Connect creates the client. The driver connects lazily, so a database that
// is down doesn't fail startup. Options in the connection string override
// the defaults set here.
func Connect(ctx context.Context, cfg config.Config, logger *slog.Logger) (*MongoDB, error) {
	opts := options.Client().
		SetAppName("legacy-mongodb-mcp-server").
		SetReadPreference(readpref.SecondaryPreferred()).
		SetReadConcern(readconcern.Local()).
		SetMaxPoolSize(5).
		ApplyURI(cfg.ConnectionString)
	client, err := mongo.NewClient(opts)
	if err != nil {
		// The driver's message can quote the connection string.
		return nil, fmt.Errorf("invalid MDB_MCP_CONNECTION_STRING")
	}
	if err := client.Connect(ctx); err != nil {
		return nil, fmt.Errorf("start MongoDB client: %w", err)
	}
	return &MongoDB{client: client, readPref: opts.ReadPreference, cfg: cfg, logger: logger}, nil
}

// Disconnect closes the client's connections.
func (m *MongoDB) Disconnect(ctx context.Context) error {
	return m.client.Disconnect(ctx)
}

// Collection returns a collection handle that reads with the client's read
// preference.
func (m *MongoDB) Collection(db, coll string) *mongo.Collection {
	return m.client.Database(db).Collection(coll)
}

// MaxTime is the maxTimeMS sent with every operation.
func (m *MongoDB) MaxTime() time.Duration { return m.cfg.Timeout }

// CountMaxTime is the maxTimeMS of the count that runs beside a find.
func (m *MongoDB) CountMaxTime() time.Duration { return min(m.cfg.Timeout, m.cfg.QueryCountTimeout) }

// Command runs an allowlisted read command with maxTimeMS and the client's
// read preference.
func (m *MongoDB) Command(ctx context.Context, db string, cmd bson.D) (bson.Raw, error) {
	cmd, err := m.readCommand(cmd)
	if err != nil {
		return nil, err
	}
	return m.client.Database(db).RunCommand(ctx, cmd, options.RunCmd().SetReadPreference(m.readPref)).DecodeBytes()
}

// Cursor runs an allowlisted read command that returns a cursor and reads
// all of it.
func (m *MongoDB) Cursor(ctx context.Context, db string, cmd bson.D) ([]bson.Raw, error) {
	cmd, err := m.readCommand(cmd)
	if err != nil {
		return nil, err
	}
	cur, err := m.client.Database(db).RunCommandCursor(ctx, cmd, options.RunCmd().SetReadPreference(m.readPref))
	if err != nil {
		return nil, err
	}
	defer func() { _ = cur.Close(context.WithoutCancel(ctx)) }()
	var docs []bson.Raw
	for cur.Next(ctx) {
		docs = append(docs, clone(cur.Current))
	}
	return docs, cur.Err()
}

func (m *MongoDB) readCommand(cmd bson.D) (bson.D, error) {
	if len(cmd) == 0 || !readCommands[cmd[0].Key] {
		return nil, fmt.Errorf("command is not allowed")
	}
	return append(cmd, bson.E{Key: "maxTimeMS", Value: m.cfg.Timeout.Milliseconds()}), nil
}

// AtLeast reports whether the server is version major.minor or later.
func (m *MongoDB) AtLeast(ctx context.Context, major, minor int32) (bool, error) {
	res, err := m.Command(ctx, "admin", bson.D{{Key: "buildInfo", Value: 1}})
	if err != nil {
		return false, err
	}
	var info struct {
		VersionArray []int32 `bson:"versionArray"`
	}
	if err := bson.Unmarshal(res, &info); err != nil {
		return false, fmt.Errorf("read server version: %w", err)
	}
	if len(info.VersionArray) < 2 {
		return false, fmt.Errorf("read server version: no versionArray")
	}
	v := info.VersionArray
	return v[0] > major || v[0] == major && v[1] >= minor, nil
}

// DocumentLimit applies the configured maximum to a requested limit, where
// nil means DefaultLimit and 0 or less means none. It reports whether the
// maximum lowered it.
func (m *MongoDB) DocumentLimit(requested *int) (limit int64, capped bool) {
	l := DefaultLimit
	if requested != nil {
		l = max(*requested, 0)
	}
	if maxDocs := m.cfg.MaxDocumentsPerQuery; maxDocs > 0 && (l == 0 || l > maxDocs) {
		return int64(maxDocs), true
	}
	return int64(l), false
}

// BytesLimit applies the configured maximum to a requested response size,
// where nil or 0 or less means DefaultResponseBytesLimit. It reports whether
// the maximum lowered it.
func (m *MongoDB) BytesLimit(requested *int) (limit int, capped bool) {
	l := DefaultResponseBytesLimit
	if requested != nil && *requested > 0 {
		l = *requested
	}
	if maxBytes := m.cfg.MaxBytesPerQuery; maxBytes > 0 && l > maxBytes {
		return maxBytes, true
	}
	return l, false
}

// CollectUntilMaxBytes reads documents until the next one would take the
// total to maxBytes. It reports whether it stopped for that reason.
func CollectUntilMaxBytes(ctx context.Context, cur *mongo.Cursor, maxBytes int) ([]bson.Raw, bool, error) {
	var docs []bson.Raw
	total := 0
	for cur.Next(ctx) {
		if total+len(cur.Current) >= maxBytes {
			return docs, true, nil
		}
		total += len(cur.Current)
		docs = append(docs, clone(cur.Current))
	}
	return docs, false, cur.Err()
}

func clone(raw bson.Raw) bson.Raw {
	return append(bson.Raw(nil), raw...)
}
