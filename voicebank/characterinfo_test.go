package voicebank_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/SladkyCitron/gotau/voicebank"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCharacterImageDecode(t *testing.T) {
	var pngData []byte
	imageData := image.NewRGBA(image.Rect(0, 0, 1, 1))
	imageData.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, imageData))
	pngData = buf.Bytes()

	fsys := fstest.MapFS{
		"profile.png": &fstest.MapFile{Data: pngData},
		"invalid.png": &fstest.MapFile{Data: []byte("not an image")},
	}

	t.Run("success", func(t *testing.T) {
		charImage := voicebank.CharacterImage{Path: "profile.png"}

		require.NoError(t, charImage.Decode(fsys))
		assert.Equal(t, "png", charImage.Format)
		if assert.NotNil(t, charImage.Image) {
			assert.Equal(t, image.Rect(0, 0, 1, 1), charImage.Image.Bounds())
		}
	})

	t.Run("missing file", func(t *testing.T) {
		err := (&voicebank.CharacterImage{Path: "missing.png"}).Decode(fsys)
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("unsupported data", func(t *testing.T) {
		err := (&voicebank.CharacterImage{Path: "invalid.png"}).Decode(fsys)
		assert.Error(t, err)
	})
}

func TestCharacterSampleDecode(t *testing.T) {
	fsys := fstest.MapFS{
		"sample.wav":  &fstest.MapFile{Data: testWAV(1234)},
		"invalid.wav": &fstest.MapFile{Data: []byte("not audio")},
	}

	t.Run("success", func(t *testing.T) {
		sample := voicebank.CharacterSample{Path: "sample.wav"}

		require.NoError(t, sample.Decode(fsys))
		assert.Equal(t, "wav", sample.Format)
		if assert.NotNil(t, sample.Sample) {
			assert.Equal(t, 1, sample.Sample.Len())
			read := make([]float32, 1)
			n, err := sample.Sample.ReadSamples(read)
			require.NoError(t, err)
			assert.Equal(t, 1, n)
			assert.InDelta(t, float32(1234)/32767, read[0], 1e-6)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		err := (&voicebank.CharacterSample{Path: "missing.wav"}).Decode(fsys)
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("unsupported data", func(t *testing.T) {
		err := (&voicebank.CharacterSample{Path: "invalid.wav"}).Decode(fsys)
		assert.Error(t, err)
	})
}

func TestOpen_StrictCharacterSampleDecodeError(t *testing.T) {
	_, err := voicebank.Open(fstest.MapFS{
		"character.txt": &fstest.MapFile{Data: []byte("sample=missing.wav\n")},
	}, voicebank.WithStrict(true))

	assert.Error(t, err)
	assert.ErrorIs(t, err, fs.ErrNotExist)
	assert.ErrorContains(t, err, "failed to decode character sample audio")
}

func testWAV(sample int16) []byte {
	data := make([]byte, 46)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 44100)
	binary.LittleEndian.PutUint32(data[28:], 88200)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], 2)
	binary.LittleEndian.PutUint16(data[44:], uint16(sample))
	return data
}
