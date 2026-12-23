package logger

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogger_NewKeepsFieldsApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	log, err := New(Config{Level: "info", Format: "json", OutputPath: path, ServiceName: "test"})
	require.NoError(t, err)

	log.New(WithRequestID(context.Background(), "r1")).Info("Request", "status", 200)
	log.New(context.Background()).Warn("Plain", "name", "x")

	file, err := os.Open(path)
	require.NoError(t, err)
	defer file.Close()
	var lines []map[string]interface{}
	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		line := map[string]interface{}{}
		require.NoError(t, json.Unmarshal(scanner.Bytes(), &line))
		lines = append(lines, line)
	}
	require.Len(t, lines, 2)
	assert.Equal(t, "Request", lines[0]["msg"])
	assert.EqualValues(t, 200, lines[0]["status"])
	assert.Equal(t, "r1", lines[0]["request_id"])
	assert.Equal(t, "test", lines[0]["service"])
	assert.Equal(t, "Plain", lines[1]["msg"])
	assert.Equal(t, "x", lines[1]["name"])
}
