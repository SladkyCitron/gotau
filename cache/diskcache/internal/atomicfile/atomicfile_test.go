package atomicfile_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SladkyCitron/gotau/cache/diskcache/internal/atomicfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getTestPath(t *testing.T) string {
	dir := t.TempDir()
	return filepath.Join(dir, "testfile.txt")
}

func TestCreateAndClose(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	// The actual destination file should not exist yet
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)

	wantData := []byte("Hello, world!")

	// Write some data
	_, err = f.Write(wantData)
	require.NoError(t, err)

	// Commit the changes (Close)
	err = f.Close()
	require.NoError(t, err)

	// Now the destination file should exist, verify contents
	gotData, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, wantData, gotData)

	// Verify permissions
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0640), info.Mode().Perm())
}

func TestCreateAndAbort(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	// The actual destination file should not exist yet
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)

	wantData := []byte("Hello, world!")

	// Write some data
	_, err = f.Write(wantData)
	require.NoError(t, err)

	// Abort the changes (Close without commit)
	err = f.Abort()
	require.NoError(t, err)

	// Now the destination file should still not exist
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCloseReplacesExistingFile(t *testing.T) {
	path := getTestPath(t)

	// Create an initial file
	err := os.WriteFile(path, []byte("Initial content"), 0640)
	require.NoError(t, err)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	wantData := []byte("New content")

	// Write some data
	_, err = f.Write(wantData)
	require.NoError(t, err)

	// Commit the changes (Close)
	err = f.Close()
	require.NoError(t, err)

	// Now the destination file should exist and contain the new data
	gotData, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, wantData, gotData)
}

func TestCloseIdempotent(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	_, err = f.WriteString("Hello, world!")
	require.NoError(t, err)

	err = f.Close()
	require.NoError(t, err)

	// Calling Close again should not cause an error
	err = f.Close()
	assert.NoError(t, err)
}

func TestAbortIdempotent(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	_, err = f.WriteString("Hello, world!")
	require.NoError(t, err)

	err = f.Abort()
	require.NoError(t, err)

	// Calling Abort again should not cause an error
	err = f.Abort()
	assert.NoError(t, err)
}

func TestCloseRenameError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "destination")

	// A directory cannot be replaced by a regular file on typical filesystems
	err := os.Mkdir(path, 0755)
	require.NoError(t, err)
	require.DirExists(t, path)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	tmpName := f.Name()

	// Attempt to commit the changes (Close)
	err = f.Close()
	require.Error(t, err)

	// The temporary file should have been removed
	_, err = os.Stat(tmpName)
	require.ErrorIs(t, err, os.ErrNotExist)

	// The destination should still be a directory
	info, statErr := os.Stat(path)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
}

func TestCreateInvalidDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent", "testfile.txt")

	f, err := atomicfile.Create(path, 0640)
	require.Error(t, err)
	assert.Nil(t, f)
}

func TestCloseAfterUnderlyingFileClosed(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	tmpName := f.Name()

	require.NoError(t, f.File.Close())

	err = f.Close()
	require.Error(t, err)

	_, err = os.Stat(tmpName)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCloseAfterAbort(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	require.NoError(t, f.Abort())

	// Should be a no-op
	require.NoError(t, f.Close())

	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestAbortAfterClose(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	_, err = f.WriteString("committed")
	require.NoError(t, err)

	require.NoError(t, f.Close())

	// Should not remove the committed file
	require.NoError(t, f.Abort())

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "committed", string(got))
}

func TestAbortAfterTemporaryFileRemoved(t *testing.T) {
	path := getTestPath(t)

	f, err := atomicfile.Create(path, 0640)
	require.NoError(t, err)

	err = os.Remove(f.Name())
	if err != nil {
		require.NoError(t, f.Abort())
		t.Skipf("platform does not allow removing an open file: %v", err)
	}

	err = f.Abort()
	require.ErrorIs(t, err, os.ErrNotExist)
}
