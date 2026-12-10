package memcache_test

import (
	"context"
	"io"
	"testing"

	"github.com/SladkyCitron/gotau/cache"
	"github.com/SladkyCitron/gotau/cache/memcache"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testKey(value string) cache.KeyFunc {
	return func(w io.Writer) {
		_, _ = io.WriteString(w, value)
	}
}

func writeCache(t *testing.T, c *memcache.Cache, key cache.KeyFunc, data string) {
	t.Helper()

	writer, err := c.Create(context.Background(), key)
	require.NoError(t, err)

	_, err = io.WriteString(writer, data)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
}

func readCache(t *testing.T, c *memcache.Cache, key cache.KeyFunc) string {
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
	c := memcache.New()

	reader, err := c.Open(context.Background(), testKey("missing"))

	require.Nil(t, reader)
	require.ErrorIs(t, err, cache.ErrNotFound)
}

func TestCreateAndOverwriteValues(t *testing.T) {
	c := memcache.New()
	key := testKey("key")

	writeCache(t, c, key, "first value")
	assert.Equal(t, "first value", readCache(t, c, key))

	writeCache(t, c, key, "replacement")
	assert.Equal(t, "replacement", readCache(t, c, key))
}

func TestCreateKeepsKeysSeparate(t *testing.T) {
	c := memcache.New()
	writeCache(t, c, testKey("first"), "first value")

	reader, err := c.Open(context.Background(), testKey("second"))

	require.Nil(t, reader)
	require.ErrorIs(t, err, cache.ErrNotFound)
}

func TestCreateSeekAndWrite(t *testing.T) {
	c := memcache.New()
	key := testKey("key")

	writer, err := c.Create(context.Background(), key)
	require.NoError(t, err)
	_, err = io.WriteString(writer, "hello world")
	require.NoError(t, err)
	offset, err := writer.Seek(6, io.SeekStart)
	require.NoError(t, err)
	require.EqualValues(t, 6, offset)
	_, err = io.WriteString(writer, "cache")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	assert.Equal(t, "hello cache", readCache(t, c, key))
}

func TestAbortDoesNotChangeCachedValue(t *testing.T) {
	c := memcache.New()
	key := testKey("key")
	writeCache(t, c, key, "existing value")

	writer, err := c.Create(context.Background(), key)
	require.NoError(t, err)
	_, err = io.WriteString(writer, "uncommitted value")
	require.NoError(t, err)
	require.NoError(t, writer.Abort())

	assert.Equal(t, "existing value", readCache(t, c, key))
}

func TestOpenCanceledContext(t *testing.T) {
	c := memcache.New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	reader, err := c.Open(ctx, testKey("key"))

	require.Nil(t, reader)
	require.ErrorIs(t, err, context.Canceled)
}

func TestCreateCanceledContext(t *testing.T) {
	c := memcache.New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	writer, err := c.Create(ctx, testKey("key"))

	require.Nil(t, writer)
	require.ErrorIs(t, err, context.Canceled)
}
