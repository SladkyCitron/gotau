package sequence_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/sequence"
	"github.com/stretchr/testify/assert"
)

func TestFlags_AppendBinary(t *testing.T) {
	flags := sequence.Flags{
		"g": -5,
		"N": sequence.OptionFlagValue,
		"B": 10,
	}
	prefix := []byte{0xaa, 0xbb}
	want := []byte{
		0xaa, 0xbb,
		0x03,
		0x01, 'B', 0x14,
		0x01, 'N', 0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01,
		0x01, 'g', 0x09,
	}

	got, err := flags.AppendBinary(prefix)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestFlags_AppendBinary_Empty(t *testing.T) {
	prefix := []byte{0xaa, 0xbb}

	got, err := (sequence.Flags{}).AppendBinary(prefix)
	assert.NoError(t, err)
	assert.Equal(t, prefix, got)
}

func TestFlags_MarshalBinary(t *testing.T) {
	flags := sequence.Flags{
		"g": -5,
		"N": sequence.OptionFlagValue,
		"B": 10,
	}
	want := []byte{
		0x03,
		0x01, 'B', 0x14,
		0x01, 'N', 0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01,
		0x01, 'g', 0x09,
	}

	got, err := flags.MarshalBinary()
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestFlags_MarshalBinary_Empty(t *testing.T) {
	got, err := (sequence.Flags{}).MarshalBinary()
	assert.NoError(t, err)
	assert.Empty(t, got)
}
