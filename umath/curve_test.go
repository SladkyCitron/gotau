package umath_test

import (
	"math"
	"testing"

	"github.com/SladkyCitron/gotau/umath"
	"github.com/stretchr/testify/assert"
)

func TestCurve_At(t *testing.T) {
	c := umath.Curve{
		{X: 0, Y: 0, Interp: umath.CurveInterpolationLinear},
		{X: 10, Y: 10},
	}

	assert.True(t, math.IsNaN(umath.Curve{}.At(0)))
	assert.True(t, math.IsNaN(c.At(-1)))
	assert.True(t, math.IsNaN(c.At(c[len(c)-1].X+1)))

	tests := []struct {
		pos  float64
		want float64
	}{
		{pos: 0, want: 0},
		{pos: 5, want: 5},
		{pos: 10, want: 10},
	}

	for _, test := range tests {
		assert.InDelta(t, test.want, c.At(test.pos), 1e-9, "tick: %f", test.pos)
	}
}

func TestCurve_At_Interpolations(t *testing.T) {
	tests := []struct {
		name   string
		interp umath.CurveInterpolation
		want   float64
	}{
		{name: "linear", interp: umath.CurveInterpolationLinear, want: 2.5},
		{name: "sine in", interp: umath.CurveInterpolationSineIn, want: 0.7612046748871322},
		{name: "sine out", interp: umath.CurveInterpolationSineOut, want: 3.826834323650898},
		{name: "sine in out", interp: umath.CurveInterpolationSineInOut, want: 1.4644660940672622},
		{name: "sine out in", interp: umath.CurveInterpolationSineOutIn, want: 3.5355339059327373},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			curve := umath.Curve{
				{X: 0, Y: 0, Interp: tt.interp},
				{X: 10, Y: 10},
			}

			assert.InDelta(t, tt.want, curve.At(2.5), 1e-12)
		})
	}
}

func TestCurve_At_InvalidInterpolation(t *testing.T) {
	curve := umath.Curve{
		{X: 0, Y: 0, Interp: umath.CurveInterpolation(255)},
		{X: 10, Y: 10},
	}

	assert.True(t, math.IsNaN(curve.At(5)))
}

func TestCurve_AtClamped(t *testing.T) {
	curve := umath.Curve{
		{X: 0, Y: 2, Interp: umath.CurveInterpolationLinear},
		{X: 10, Y: 12},
	}

	assert.Equal(t, 0.0, umath.Curve{}.AtClamped(5))
	assert.Equal(t, 2.0, curve.AtClamped(-1))
	assert.Equal(t, 2.0, curve.AtClamped(0))
	assert.Equal(t, 7.0, curve.AtClamped(5))
	assert.Equal(t, 12.0, curve.AtClamped(10))
	assert.Equal(t, 12.0, curve.AtClamped(11))
}

func TestCurve_AtClamped_SinglePoint(t *testing.T) {
	curve := umath.Curve{{X: 5, Y: 3}}

	assert.Equal(t, 3.0, curve.AtClamped(0))
	assert.Equal(t, 3.0, curve.AtClamped(5))
	assert.Equal(t, 3.0, curve.AtClamped(10))
}
