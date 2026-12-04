package external_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/concat"
	"github.com/SladkyCitron/gotau/concat/external"
	"github.com/stretchr/testify/assert"
)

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
