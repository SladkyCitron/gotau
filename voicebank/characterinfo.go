package voicebank

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io/fs"
	"strings"

	"github.com/SladkyCitron/resona/codec"
	_ "github.com/SladkyCitron/resona/codec/au"
	_ "github.com/SladkyCitron/resona/codec/qoa"
	_ "github.com/SladkyCitron/resona/codec/wav"
	_ "golang.org/x/image/bmp"
	"golang.org/x/text/transform"
)

// CharacterInfo represents metadata about the voicebank character (i.e. character.txt).
type CharacterInfo struct {
	// Name is the character's name.
	Name string

	// Author is the creator or voice actor of the voicebank or character.
	Author string

	// Website is a website URL associated with the character.
	Website string

	// Image is the character's profile image. It is only valid
	// if the image field in the character.txt file is present.
	Image *CharacterImage

	// Sample is the character's sample audio. It is only valid
	// if the sample field in the character.txt file is present.
	Sample *CharacterSample

	// Extra contains unrecognized or unsupported lines from character.txt.
	Extra string
}

// CharacterImage represents a character profile image referenced by character.txt.
type CharacterImage struct {
	// Path is the filesystem path to the image file.
	Path string

	// Image is the decoded image. It may be nil.
	// It gets populated by a call to [CharacterImage.Decode] or
	// by [Open] if asset decoding is enabled.
	Image image.Image

	// Format is the detected image format (e.g. png). It may be empty.
	// It gets populated by a call to [CharacterImage.Decode] or
	// by [Open] if asset decoding is enabled.
	Format string
}

// Decode reads and decodes the profile image file.
//
// By default, Decode supports PNG and BMP images. Additional image codecs must
// be imported separately. For example, to load a JPEG image, it suffices to have
//
//	import _ "image/jpeg"
//
// either in the program's package or somewhere in the import section.
//
// Returns an error if the file cannot be opened or decoded with the available decoders.
func (i *CharacterImage) Decode(fsys fs.FS) (retErr error) {
	f, err := fsys.Open(i.Path)
	if err != nil {
		return err
	}
	defer func() {
		if err := f.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("failed to close character image: %w", err))
		}
	}()

	img, format, err := image.Decode(f)
	if err != nil {
		return err
	}

	i.Image = img
	i.Format = format

	return nil
}

// CharacterSample represents a character sample audio referenced by character.txt.
type CharacterSample struct {
	// Path is the filesystem path to the sample audio file.
	Path string

	// Sample is the decoded sample audio. It may be nil.
	// It gets populated by a call to [CharacterSample.Decode] or
	// by [Open] if asset decoding is enabled.
	Sample codec.Decoder

	// Format is the detected sample audio format (e.g. wav). It may be empty.
	// It gets populated by a call to [CharacterSample.Decode] or
	// by [Open] if asset decoding is enabled.
	Format string
}

// Decode reads and decodes the sample audio file.
//
// By default, Decode supports AU, WAV, and QOA files and uses [Resona]
// for decoding audio files. Additional audio codecs must
// be imported separately. For example, to load a MP3 file, it suffices to have
//
//	import _ "github.com/SladkyCitron/resona/codec/mp3"
//
// either in the program's package or somewhere in the import section.
//
// Returns an error if the file cannot be opened or decoded with the available codecs.
//
// [Resona]: https://github.com/SladkyCitron/resona
func (s *CharacterSample) Decode(fsys fs.FS) (retErr error) {
	f, err := fsys.Open(s.Path)
	if err != nil {
		return err
	}
	defer func() {
		if err := f.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("failed to close character sample: %w", err))
		}
	}()

	dec, format, err := codec.Decode(f)
	if err != nil {
		return err
	}

	s.Sample = dec
	s.Format = format

	return nil
}

func parseCharacterInfo(fsys fs.FS, cfg *voicebankConfig) (info *CharacterInfo, retErr error) {
	f, err := fsys.Open("character.txt")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := f.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("failed to close character.txt: %w", err))
		}
	}()

	// we can't use ini package here because character.txt can contain
	// arbitrary and malformed lines which ini would reject

	scan := bufio.NewScanner(transform.NewReader(f, cfg.fileEncoding.NewDecoder()))

	info = &CharacterInfo{}

	for scan.Scan() {
		// valid values: name, author, web, image, sample
		// the rest is gonna be put in Extra
		line := scan.Text()
		key, value, ok := strings.Cut(line, "=")
		if ok {
			key = strings.TrimSpace(key)
			value := strings.TrimSpace(value)
			switch key {
			case "name":
				info.Name = value
			case "author":
				info.Author = value
			case "web":
				info.Website = value
			case "image":
				info.Image = &CharacterImage{}
				value = strings.ReplaceAll(value, "\\", "/")
				info.Image.Path = value
				if cfg.decodeAssets {
					if err := info.Image.Decode(fsys); err != nil && cfg.strict {
						return nil, fmt.Errorf("failed to decode character image: %w", err)
					}
				}
			case "sample":
				info.Sample = &CharacterSample{}
				value = strings.ReplaceAll(value, "\\", "/")
				info.Sample.Path = value
				if cfg.decodeAssets {
					if err := info.Sample.Decode(fsys); err != nil && cfg.strict {
						return nil, fmt.Errorf("failed to decode character sample audio: %w", err)
					}
				}
			}
		} else {
			info.Extra += line + "\n"
		}

	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	return info, nil
}
