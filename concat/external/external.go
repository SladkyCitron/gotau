// Package external implements an external concatenator.
package external

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/SladkyCitron/gotau/concat"
	"github.com/SladkyCitron/gotau/internal/timeutil"
	"github.com/SladkyCitron/resona/afmt"
	"github.com/SladkyCitron/resona/aio"
	"github.com/SladkyCitron/resona/codec/wav"
	"github.com/zeebo/xxh3"
)

var _ concat.Concatenator = (*Concatenator)(nil)

// Concatenator is a concatenator that uses an external command-line
// UTAU wavtool program to perform concatenation.
type Concatenator struct {
	// ConfigureCmd is an optional hook that allows configuring the
	// exec.Cmd before running it.
	ConfigureCmd func(cmd *exec.Cmd)

	cmdName   string
	sampleFmt afmt.SampleFormat
}

// New creates a new [Concatenator] with the given program name and
// sample format for encoding temporary WAV files for passing into the concatenator.
//
// The program should be a command-line UTAU wavtool (e.g. wavtool, wavtool-yawu, etc.)
// that accepts tail and note WAV file paths and
// other parameters as arguments and concatenates accordingly.
func New(name string, sampleFmt afmt.SampleFormat) *Concatenator {
	return &Concatenator{cmdName: name, sampleFmt: sampleFmt}
}

func (c *Concatenator) Concatenate(tail []float32, note []float32, cfg concat.ConcatenateConfig) ([]float32, error) {
	if len(cfg.Envelope) < 4 || len(cfg.Envelope) > 5 {
		return nil, errors.New("envelope curve must have 4 or 5 points")
	}

	tailWav, noteWav, err := c.createTempWav(tail, note, cfg)
	if err != nil {
		return nil, fmt.Errorf("external: failed to create temporary wav files: %w", err)
	}

	// most wavtools have TPQN 480 hardcoded so if our TPQN is 480 we use the wavtool length syntax
	// and if it's anything other than 480 then we calculate the length here instead
	length := FormatLength(cfg)

	args := []string{
		tailWav,                               // output file
		noteWav,                               // input file
		formatNumber(cfg.Offset),              // STP
		length,                                // note length
		formatNumber(cfg.Envelope[0].X),       // p1
		formatNumber(cfg.Envelope[1].X),       // p2
		formatNumber(cfg.Envelope[2].X),       // p3
		formatNumber(cfg.Envelope[0].Y * 100), // v1
		formatNumber(cfg.Envelope[1].Y * 100), // v2
		formatNumber(cfg.Envelope[2].Y * 100), // v3
		formatNumber(cfg.Envelope[3].Y * 100), // v4
		formatNumber(cfg.Overlap),             // overlap
		formatNumber(cfg.Envelope[3].X),       // p4
	}
	if len(cfg.Envelope) >= 5 {
		args = append(
			args,
			formatNumber(cfg.Envelope[4].X),     // p5
			formatNumber(cfg.Envelope[4].Y*100), // v5
		)
	}
	cmd := exec.Command(c.cmdName, args...)
	if c.ConfigureCmd != nil {
		c.ConfigureCmd(cmd)
	}
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("external: failed to run wavtool command: %w", err)
	}

	if err := os.Remove(noteWav); err != nil {
		return nil, fmt.Errorf("external: failed to remove temporary note wav file: %w", err)
	}

	if _, err := os.Stat(tailWav); err == nil || !errors.Is(err, os.ErrNotExist) {
		// wav path
		f, err := os.Open(tailWav)
		if err != nil {
			return nil, fmt.Errorf("external: failed to open temporary output wav: %w", err)
		}
		deco, err := wav.NewDecoder(f)
		if err != nil {
			return nil, fmt.Errorf("external: failed to decode temporary output wav: %w", err)
		}
		out, err := aio.ReadAll(deco)
		if err != nil {
			return nil, fmt.Errorf("external: failed to read temporary output wav: %w", err)
		}
		if err := f.Close(); err != nil {
			return nil, fmt.Errorf("external: failed to close temporary output wav: %w", err)
		}
		if err := os.Remove(f.Name()); err != nil {
			return nil, fmt.Errorf("external: failed to remove temporary output wav: %w", err)
		}
		return out, nil
	} else {
		// whd + dat path
		whdPath := tailWav[:len(tailWav)-len(filepath.Ext(tailWav))] + ".whd"
		datPath := tailWav[:len(tailWav)-len(filepath.Ext(tailWav))] + ".dat"

		whdFile, err := os.Open(whdPath)
		if err != nil {
			return nil, fmt.Errorf("external: failed to open temporary whd: %w", err)
		}
		datFile, err := os.Open(datPath)
		if err != nil {
			return nil, fmt.Errorf("external: failed to open temporary dat: %w", err)
		}
		r := io.MultiReader(whdFile, datFile)
		deco, err := wav.NewDecoder(r)
		if err != nil {
			return nil, fmt.Errorf("external: failed to decode output wav: %w", err)
		}
		out, err := aio.ReadAll(deco)
		if err != nil {
			return nil, fmt.Errorf("external: failed to read output wav: %w", err)
		}
		if err := whdFile.Close(); err != nil {
			return nil, fmt.Errorf("external: failed to close temporary whd: %w", err)
		}
		if err := datFile.Close(); err != nil {
			return nil, fmt.Errorf("external: failed to close temporary dat: %w", err)
		}
		if err := os.Remove(whdFile.Name()); err != nil {
			return nil, fmt.Errorf("external: failed to remove temporary whd: %w", err)
		}
		if err := os.Remove(datFile.Name()); err != nil {
			return nil, fmt.Errorf("external: failed to remove temporary dat: %w", err)
		}
		return out, nil
	}
}

// FormatLength formats the length of a note for passing to an external wavtool.
// If the resolution is 480, it uses the wavtool length syntax (duration@tempo+lengthDelta).
// If the resolution is not 480, it calculates the length in milliseconds and adds the lengthDelta.
func FormatLength(cfg concat.ConcatenateConfig) string {
	if cfg.Resolution != 480 {
		return formatNumber(timeutil.TicksToSeconds(cfg.Duration, cfg.Resolution, cfg.Tempo)*1000 + cfg.LengthDelta)
	}
	delta := formatNumber(cfg.LengthDelta)
	if cfg.LengthDelta >= 0 {
		delta = "+" + delta
	}
	return strconv.Itoa(cfg.Duration) + "@" + formatNumber(cfg.Tempo) + delta
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func (c *Concatenator) createTempWav(tail []float32, note []float32, cfg concat.ConcatenateConfig) (tailPath, notePath string, retErr error) {
	// create filename
	h := xxh3.New()
	_, _ = h.WriteString(c.cmdName)
	_ = binary.Write(h, binary.LittleEndian, tail)
	_ = binary.Write(h, binary.LittleEndian, note)
	_ = binary.Write(h, binary.LittleEndian, cfg.Offset)
	_ = binary.Write(h, binary.LittleEndian, int64(cfg.Duration))
	_ = binary.Write(h, binary.LittleEndian, cfg.Tempo)
	_ = binary.Write(h, binary.LittleEndian, int64(cfg.Resolution))
	_ = binary.Write(h, binary.LittleEndian, cfg.LengthDelta)
	_ = binary.Write(h, binary.LittleEndian, cfg.Overlap)
	_ = binary.Write(h, binary.LittleEndian, uint64(len(cfg.Envelope)))
	for i := range cfg.Envelope {
		_ = binary.Write(h, binary.LittleEndian, cfg.Envelope[i].X)
		_ = binary.Write(h, binary.LittleEndian, cfg.Envelope[i].Y)
	}
	sum := h.Sum64()
	tailPath = filepath.Join(os.TempDir(), fmt.Sprintf("gotau-externalconcat-tail-%016x.wav", sum))
	notePath = filepath.Join(os.TempDir(), fmt.Sprintf("gotau-externalconcat-note-%016x.wav", sum))

	var wavFormat uint16
	switch c.sampleFmt.Encoding {
	case afmt.SampleEncodingInt, afmt.SampleEncodingUint:
		wavFormat = wav.FormatInt
	case afmt.SampleEncodingFloat:
		wavFormat = wav.FormatFloat
	default:
		return "", "", fmt.Errorf("invalid sample format: %s", c.sampleFmt.String())
	}

	tailFile, err := os.Create(tailPath)
	if err != nil {
		return "", "", err
	}
	defer func() {
		if err := tailFile.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("failed to close temporary tail wav: %w", err))
			if removeErr := os.Remove(tailPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				retErr = errors.Join(retErr, fmt.Errorf("failed to remove temporary tail wav: %w", removeErr))
			}
		}
	}()
	tailEnc, err := wav.NewEncoder(tailFile, cfg.AudioFormat, c.sampleFmt, wavFormat)
	if err != nil {
		return "", "", err
	}
	if _, err := tailEnc.WriteSamples(tail); err != nil {
		return "", "", err
	}
	if err := tailEnc.Close(); err != nil {
		return "", "", err
	}

	noteFile, err := os.Create(notePath)
	if err != nil {
		return "", "", err
	}
	defer func() {
		if err := noteFile.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("failed to close temporary note wav: %w", err))
		}
	}()
	noteEnc, err := wav.NewEncoder(noteFile, cfg.AudioFormat, c.sampleFmt, wavFormat)
	if err != nil {
		return "", "", err
	}
	if _, err := noteEnc.WriteSamples(note); err != nil {
		return "", "", err
	}
	if err := noteEnc.Close(); err != nil {
		return "", "", err
	}

	return tailPath, notePath, nil
}
