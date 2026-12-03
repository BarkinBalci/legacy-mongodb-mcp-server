package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	const uri = "mongodb://db:27017/"
	cases := []struct {
		name    string
		env     map[string]string
		check   func(t *testing.T, cfg Config)
		wantErr string
	}{
		{
			name: "defaults",
			env:  map[string]string{"MDB_MCP_CONNECTION_STRING": uri},
			check: func(t *testing.T, cfg Config) {
				assert.Equal(t, TransportStdio, cfg.Transport)
				assert.Equal(t, "127.0.0.1:3000", cfg.HTTPAddr())
				assert.False(t, cfg.IndexCheck)
				assert.True(t, cfg.DisableServerSideJS)
				assert.Equal(t, 100, cfg.MaxDocumentsPerQuery)
				assert.Equal(t, 30*time.Second, cfg.Timeout)
				assert.Equal(t, 10*time.Second, cfg.QueryCountTimeout)
			},
		},
		{
			name: "overrides and empty values",
			env: map[string]string{
				"MDB_MCP_CONNECTION_STRING": uri, "MDB_MCP_TRANSPORT": "http", "MDB_MCP_HTTP_PORT": "",
				"MDB_MCP_INDEX_CHECK": "true", "MDB_MCP_DISABLED_TOOLS": " find, metadata ,", "MDB_MCP_TIMEOUT_MS": "5000",
			},
			check: func(t *testing.T, cfg Config) {
				assert.Equal(t, TransportHTTP, cfg.Transport)
				assert.Equal(t, 3000, cfg.HTTPPort)
				assert.True(t, cfg.IndexCheck)
				assert.Equal(t, []string{"find", "metadata"}, cfg.DisabledTools)
				assert.Equal(t, 5*time.Second, cfg.Timeout)
			},
		},
		{
			name:    "missing connection string",
			env:     map[string]string{},
			wantErr: `"MDB_MCP_CONNECTION_STRING" should not be empty`,
		},
		{
			name:    "non-loopback host",
			env:     map[string]string{"MDB_MCP_CONNECTION_STRING": uri, "MDB_MCP_TRANSPORT": "http", "MDB_MCP_HTTP_HOST": "0.0.0.0"},
			wantErr: "MDB_MCP_DANGEROUS_HOST_BINDING",
		},
		{
			name: "non-loopback host allowed",
			env: map[string]string{"MDB_MCP_CONNECTION_STRING": uri, "MDB_MCP_TRANSPORT": "http", "MDB_MCP_HTTP_HOST": "0.0.0.0",
				"MDB_MCP_DANGEROUS_HOST_BINDING": "true"},
			check: func(t *testing.T, cfg Config) { assert.Equal(t, "0.0.0.0:3000", cfg.HTTPAddr()) },
		},
		{
			name:    "invalid values",
			env:     map[string]string{"MDB_MCP_CONNECTION_STRING": uri, "MDB_MCP_INDEX_CHECK": "maybe", "MDB_MCP_TIMEOUT_MS": "30s"},
			wantErr: `parse error on field "IndexCheck"`,
		},
		{
			name:    "rules",
			env:     map[string]string{"MDB_MCP_CONNECTION_STRING": uri, "MDB_MCP_TRANSPORT": "sse", "MDB_MCP_HTTP_PORT": "70000"},
			wantErr: "MDB_MCP_TRANSPORT must be \"stdio\" or \"http\"\nMDB_MCP_HTTP_PORT must be between 0 and 65535",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Load(tc.env)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			tc.check(t, cfg)
		})
	}
}
