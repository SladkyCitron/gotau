package external_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SladkyCitron/gotau/concat"
	"github.com/SladkyCitron/gotau/concat/external"
	"github.com/SladkyCitron/gotau/umath"
	"github.com/SladkyCitron/resona/afmt"
	"github.com/SladkyCitron/resona/freq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const concatenatorHelperEnv = "GOTAU_EXTERNAL_CONCATENATOR_TEST_HELPER"

func TestExternalCommandHelper(t *testing.T) {
	if os.Getenv(concatenatorHelperEnv) == "" {
		return
	}

	args := commandArgs(t)
	require.Contains(t, []int{13, 15}, len(args))
	if capture := os.Getenv(concatenatorHelperEnv + "_ARGS"); capture != "" {
		require.NoError(t, os.WriteFile(capture, []byte(strings.Join(args, "\n")), 0600))
	}

	note, err := os.ReadFile(args[1])
	require.NoError(t, err)
	if os.Getenv(concatenatorHelperEnv) == "split" {
		dataIndex := bytes.Index(note, []byte("data"))
		require.NotEqual(t, -1, dataIndex)
		dataStart := dataIndex + 8
		require.NoError(t, os.Remove(args[0]))
		whdPath := strings.TrimSuffix(args[0], filepath.Ext(args[0])) + ".whd"
		datPath := strings.TrimSuffix(args[0], filepath.Ext(args[0])) + ".dat"
		require.NoError(t, os.WriteFile(whdPath, note[:dataStart], 0600))
		require.NoError(t, os.WriteFile(datPath, note[dataStart:], 0600))
		return
	}
	require.NoError(t, os.WriteFile(args[0], note, 0600))
}

func TestFormatLengthPreservesFractionalMilliseconds(t *testing.T) {
	assert.Equal(t, "240@120.5+12.25", external.FormatLength(concat.ConcatenateConfig{
		Duration:    240,
		Tempo:       120.5,
		Resolution:  480,
		LengthDelta: 12.25,
	}))
	assert.Equal(t, "240@120-117.00000000000011", external.FormatLength(concat.ConcatenateConfig{
		Duration:    240,
		Tempo:       120,
		Resolution:  480,
		LengthDelta: -117.00000000000011,
	}))
	assert.Equal(t, "112.5", external.FormatLength(concat.ConcatenateConfig{
		Duration:    240,
		Tempo:       120,
		Resolution:  960,
		LengthDelta: -12.5,
	}))
}

func TestConcatenateFourPointEnvelope(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "args")
	c := external.New("wavtool", testSampleFormat())
	configureConcatenatorHelper(c, capture, "run")
	cfg := testConcatenateConfig(umath.Envelope{
		{X: 0, Y: 0.1},
		{X: 10, Y: 0.5},
		{X: 20, Y: 0.75},
		{X: 30, Y: 1},
	})

	out, err := c.Concatenate([]float32{0.25}, []float32{-0.5, 0.75}, cfg)
	require.NoError(t, err)
	assert.InDeltaSlice(t, []float32{-0.5, 0.75}, out, 1e-4)

	args := readCapturedArgs(t, capture)
	require.Len(t, args, 13)
	assert.Equal(t, []string{"1.5", "240@120+10", "0", "10", "20", "10", "50", "75", "100", "5", "30"}, args[2:])
	assertFileRemoved(t, args[0])
	assertFileRemoved(t, args[1])
}

func TestConcatenateFivePointEnvelope(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "args")
	c := external.New("wavtool", testSampleFormat())
	configureConcatenatorHelper(c, capture, "run")
	cfg := testConcatenateConfig(umath.Envelope{
		{X: 0, Y: 0.1},
		{X: 10, Y: 0.5},
		{X: 20, Y: 0.75},
		{X: 30, Y: 1},
		{X: 40, Y: 0},
	})

	out, err := c.Concatenate([]float32{0}, []float32{0.125}, cfg)
	require.NoError(t, err)
	assert.InDeltaSlice(t, []float32{0.125}, out, 1e-4)

	args := readCapturedArgs(t, capture)
	require.Len(t, args, 15)
	assert.Equal(t, []string{"1.5", "240@120+10", "0", "10", "20", "10", "50", "75", "100", "5", "30", "40", "0"}, args[2:])
	assertFileRemoved(t, args[0])
	assertFileRemoved(t, args[1])
}

func TestConcatenateHeaderAndDataOutput(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "args")
	c := external.New("wavtool", testSampleFormat())
	configureConcatenatorHelper(c, capture, "split")
	cfg := testConcatenateConfig(umath.Envelope{
		{X: 0, Y: 0},
		{X: 10, Y: 0.5},
		{X: 20, Y: 1},
		{X: 30, Y: 1},
	})

	out, err := c.Concatenate([]float32{0}, []float32{0.25, -0.75}, cfg)
	require.NoError(t, err)
	assert.InDeltaSlice(t, []float32{0.25, -0.75}, out, 1e-4)

	args := readCapturedArgs(t, capture)
	whdPath := strings.TrimSuffix(args[0], filepath.Ext(args[0])) + ".whd"
	datPath := strings.TrimSuffix(args[0], filepath.Ext(args[0])) + ".dat"
	assertFileRemoved(t, whdPath)
	assertFileRemoved(t, datPath)
	assertFileRemoved(t, args[1])
}

func TestConcatenateRejectsInvalidEnvelope(t *testing.T) {
	c := external.New("wavtool", testSampleFormat())

	out, err := c.Concatenate(nil, nil, testConcatenateConfig(umath.Envelope{
		{X: 0, Y: 0},
		{X: 10, Y: 1},
		{X: 20, Y: 1},
	}))

	assert.Nil(t, out)
	assert.EqualError(t, err, "envelope curve must have 4 or 5 points")
}

func TestConcatenateRejectsInvalidSampleFormat(t *testing.T) {
	c := external.New("wavtool", afmt.SampleFormat{BitDepth: 16})

	out, err := c.Concatenate([]float32{0}, []float32{0}, testConcatenateConfig(umath.Envelope{
		{X: 0, Y: 0},
		{X: 10, Y: 0.5},
		{X: 20, Y: 1},
		{X: 30, Y: 1},
	}))

	assert.Nil(t, out)
	assert.ErrorContains(t, err, "external: failed to create temporary wav files")
	assert.ErrorContains(t, err, "invalid sample format")
}

func configureConcatenatorHelper(c *external.Concatenator, capture, mode string) {
	c.ConfigureCmd = func(cmd *exec.Cmd) {
		cmd.Path = os.Args[0]
		cmd.Err = nil
		cmd.Args = append([]string{os.Args[0], "-test.run=^TestExternalCommandHelper$", "--"}, cmd.Args[1:]...)
		cmd.Env = append(os.Environ(), concatenatorHelperEnv+"="+mode, concatenatorHelperEnv+"_ARGS="+capture)
	}
}

func commandArgs(t *testing.T) []string {
	t.Helper()
	for i, arg := range os.Args {
		if arg == "--" {
			return os.Args[i+1:]
		}
	}
	t.Fatal("missing helper argument separator")
	return nil
}

func readCapturedArgs(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.Split(string(data), "\n")
}

func assertFileRemoved(t *testing.T, path string) {
	t.Helper()
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func testSampleFormat() afmt.SampleFormat {
	return afmt.SampleFormat{
		BitDepth: 16,
		Encoding: afmt.SampleEncodingInt,
		Endian:   binary.LittleEndian,
	}
}

func testConcatenateConfig(envelope umath.Envelope) concat.ConcatenateConfig {
	return concat.ConcatenateConfig{
		Offset:      1.5,
		Duration:    240,
		Tempo:       120,
		Resolution:  480,
		LengthDelta: 10,
		Overlap:     5,
		Envelope:    envelope,
		AudioFormat: afmt.Format{SampleRate: freq.Frequency(44100) * freq.Hertz, NumChannels: 1},
	}
}
