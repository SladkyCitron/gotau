package external_test

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SladkyCitron/gotau/resampler"
	"github.com/SladkyCitron/gotau/resampler/external"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/resona/afmt"
	"github.com/SladkyCitron/resona/aio"
	"github.com/SladkyCitron/resona/freq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gitlab.com/gomidi/midi/v2"
)

const resamplerHelperEnv = "GOTAU_EXTERNAL_RESAMPLER_TEST_HELPER"

func TestExternalCommandHelper(t *testing.T) {
	if os.Getenv(resamplerHelperEnv) == "" {
		return
	}

	args := commandArgs(t)
	require.GreaterOrEqual(t, len(args), 2)
	if capture := os.Getenv(resamplerHelperEnv + "_ARGS"); capture != "" {
		require.NoError(t, os.WriteFile(capture, []byte(strings.Join(args, "\n")), 0600))
	}
	if os.Getenv(resamplerHelperEnv) == "fail" {
		t.Fatal("deliberate external resampler failure")
	}

	if len(args) == 5 {
		input := args[0]
		ext := filepath.Ext(input)
		analysisPath := strings.TrimSuffix(input, ext) + strings.ReplaceAll(ext, ".", "_") + ".frq"
		require.NoError(t, os.WriteFile(analysisPath, []byte("analysis"), 0600))
		require.NoError(t, os.WriteFile(args[1], nil, 0600))
		return
	}

	input, err := os.ReadFile(args[0])
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(args[1], input, 0600))
}

func TestResamplerIdentity(t *testing.T) {
	r := external.New("resampler", ".frq", testSampleFormat())

	assert.Equal(t, "external:resampler:.frq", r.ID())
	assert.Equal(t, ".frq", r.AnalysisExt())
}

func TestResampler_Resample(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "args")
	r := external.New("resampler", ".frq", testSampleFormat())
	configureResamplerHelper(r, capture)
	cfg := testResampleConfig()
	cfg.Flags = sequence.Flags{"B": 2, "g": -1}
	cfg.FlagsString = "g-1B2"

	out, err := r.Resample(&testSampleReader{samples: []float32{0.25, -0.5}}, cfg)
	require.NoError(t, err)
	assert.InDeltaSlice(t, []float32{0.25, -0.5}, readAllSamples(t, out), 1e-4)

	args := readCapturedArgs(t, capture)
	require.Len(t, args, 13)
	assert.Equal(t, []string{"C4", "100", "g-1B2", "12.5", "234.5", "45", "-12", "80", "25", "!120", "AA#1#Bk"}, args[2:])
	assertFileRemoved(t, args[0])
	assertFileRemoved(t, args[1])
}

func TestResampler_ResampleWithAnalysis(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "args")
	r := external.New("resampler", ".frq", testSampleFormat())
	configureResamplerHelper(r, capture)

	out, err := r.ResampleWithAnalysis(&testSampleReader{samples: []float32{0.125}}, strings.NewReader("input analysis"), testResampleConfig())
	require.NoError(t, err)
	assert.InDeltaSlice(t, []float32{0.125}, readAllSamples(t, out), 1e-4)

	args := readCapturedArgs(t, capture)
	require.Len(t, args, 13)
	analysisPath := strings.TrimSuffix(args[0], filepath.Ext(args[0])) + "_wav.frq"
	assertFileRemoved(t, args[0])
	assertFileRemoved(t, analysisPath)
	assertFileRemoved(t, args[1])
}

func TestResampler_ResampleWithNilAnalysisUsesResample(t *testing.T) {
	r := external.New("resampler", ".frq", testSampleFormat())
	configureResamplerHelper(r, "")

	out, err := r.ResampleWithAnalysis(&testSampleReader{samples: []float32{0.5}}, nil, testResampleConfig())
	require.NoError(t, err)
	assert.InDeltaSlice(t, []float32{0.5}, readAllSamples(t, out), 1e-4)
}

func TestResampler_Analyze(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "args")
	r := external.New("resampler", ".frq", testSampleFormat())
	configureResamplerHelper(r, capture)

	analysis, err := r.Analyze(&testSampleReader{samples: []float32{0.25}}, testAudioFormat())
	require.NoError(t, err)
	data, err := io.ReadAll(analysis)
	require.NoError(t, err)
	assert.Equal(t, "analysis", string(data))
	args := readCapturedArgs(t, capture)
	assert.Equal(t, []string{"0", "0", "GN"}, args[2:])
	require.NoError(t, analysis.Close())
	assertFileRemoved(t, args[1])
}

func TestResampler_ResampleReportsCommandFailure(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "args")
	r := external.New("resampler", ".frq", testSampleFormat())
	r.ConfigureCmd = func(cmd *exec.Cmd) {
		configureHelperCommand(cmd, resamplerHelperEnv, "fail", capture)
	}

	out, err := r.Resample(&testSampleReader{samples: []float32{0.25}}, testResampleConfig())

	assert.Nil(t, out)
	assert.ErrorContains(t, err, "external: failed to run resampler command")
	args := readCapturedArgs(t, capture)
	require.NoError(t, os.Remove(args[0]))
	assertFileRemoved(t, args[0])
}

func configureResamplerHelper(r *external.Resampler, capture string) {
	r.ConfigureCmd = func(cmd *exec.Cmd) {
		configureHelperCommand(cmd, resamplerHelperEnv, "run", capture)
	}
}

func configureHelperCommand(cmd *exec.Cmd, envName, mode, capture string) {
	cmd.Path = os.Args[0]
	cmd.Err = nil
	cmd.Args = append([]string{os.Args[0], "-test.run=^TestExternalCommandHelper$", "--"}, cmd.Args[1:]...)
	cmd.Env = append(os.Environ(), envName+"="+mode)
	if capture != "" {
		cmd.Env = append(cmd.Env, envName+"_ARGS="+capture)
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

func assertFileRemoved(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	return assert.ErrorIs(t, err, os.ErrNotExist)
}

func readAllSamples(t *testing.T, reader aio.SampleReader) []float32 {
	t.Helper()
	var out []float32
	buf := make([]float32, 16)
	for {
		n, err := reader.ReadSamples(buf)
		out = append(out, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return out
		}
		require.NoError(t, err)
	}
}

type testSampleReader struct {
	samples []float32
}

func (r *testSampleReader) ReadSamples(p []float32) (int, error) {
	if len(r.samples) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.samples)
	r.samples = r.samples[n:]
	return n, nil
}

func testSampleFormat() afmt.SampleFormat {
	return afmt.SampleFormat{
		BitDepth: 16,
		Encoding: afmt.SampleEncodingInt,
		Endian:   binary.LittleEndian,
	}
}

func testAudioFormat() afmt.Format {
	return afmt.Format{SampleRate: freq.Frequency(44100) * freq.Hertz, NumChannels: 1}
}

func testResampleConfig() resampler.ResampleConfig {
	return resampler.ResampleConfig{
		Pitch:       midi.Note(60),
		Velocity:    100,
		Offset:      12.5,
		Length:      234.5,
		Consonant:   45,
		Cutoff:      -12,
		Intensity:   0.8,
		Modulation:  0.25,
		Tempo:       120,
		PitchBend:   []float64{0, 0, 100},
		AudioFormat: testAudioFormat(),
	}
}
