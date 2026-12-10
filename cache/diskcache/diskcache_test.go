package diskcache_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/SladkyCitron/gotau/cache"
	"github.com/SladkyCitron/gotau/cache/diskcache"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testKey(value string) cache.KeyFunc {
	return func(w io.Writer) {
		_, _ = io.WriteString(w, value)
	}
}

func writeCache(t *testing.T, c *diskcache.Cache, key cache.KeyFunc, data string) {
	t.Helper()

	writer, err := c.Create(context.Background(), key)
	require.NoError(t, err)

	_, err = io.WriteString(writer, data)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
}

func readCache(t *testing.T, c *diskcache.Cache, key cache.KeyFunc) string {
	t.Helper()

	reader, err := c.Open(context.Background(), key)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, reader.Close())
	}()

	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	return string(data)
}

func TestOpenMissingKey(t *testing.T) {
	c := diskcache.New(t.TempDir(), ".cache")

	reader, err := c.Open(context.Background(), testKey("missing"))

	require.Nil(t, reader)
	require.ErrorIs(t, err, cache.ErrNotFound)
}

func TestOpenPathIsNotDirectory(t *testing.T) {
	basePath := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(basePath, nil, 0600))
	c := diskcache.New(basePath, ".cache")

	reader, err := c.Open(context.Background(), testKey("key"))

	require.Nil(t, reader)
	require.Error(t, err)
	require.NotErrorIs(t, err, cache.ErrNotFound)
	assert.ErrorContains(t, err, "diskcache: failed to open cached file")
}

func TestCreatePersistsAndOverwritesValues(t *testing.T) {
	path := t.TempDir()
	key := testKey("key")
	c := diskcache.New(path, ".cache")

	writeCache(t, c, key, "first value")
	assert.Equal(t, "first value", readCache(t, c, key))

	// A new cache instance should read the value from the same directory.
	reopened := diskcache.New(path, ".cache")
	assert.Equal(t, "first value", readCache(t, reopened, key))

	writeCache(t, c, key, "replacement")
	assert.Equal(t, "replacement", readCache(t, c, key))
}

func TestCreatePathIsNotDirectory(t *testing.T) {
	basePath := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(basePath, nil, 0600))
	c := diskcache.New(basePath, "")

	writer, err := c.Create(context.Background(), testKey("key"))

	require.Nil(t, writer)
	require.Error(t, err)
	assert.ErrorContains(t, err, "diskcache: failed to create cache directory")
}

func TestCreateKeepsKeysSeparate(t *testing.T) {
	c := diskcache.New(t.TempDir(), "")
	writeCache(t, c, testKey("first"), "first value")

	reader, err := c.Open(context.Background(), testKey("second"))

	require.Nil(t, reader)
	require.ErrorIs(t, err, cache.ErrNotFound)
}

func TestOpenCanceledContext(t *testing.T) {
	c := diskcache.New(t.TempDir(), "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	reader, err := c.Open(ctx, testKey("key"))

	require.Nil(t, reader)
	require.ErrorIs(t, err, context.Canceled)
}

func TestCreateCanceledContext(t *testing.T) {
	c := diskcache.New(t.TempDir(), "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	writer, err := c.Create(ctx, testKey("key"))

	require.Nil(t, writer)
	require.ErrorIs(t, err, context.Canceled)
}

func TestDir(t *testing.T) {
	cacheDir, err := os.UserCacheDir()
	require.NoError(t, err)

	want := filepath.Join(cacheDir, t.Name())
	got, err := diskcache.Dir(t.Name())
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
