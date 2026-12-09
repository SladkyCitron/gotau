// Package voicebank provides support for reading UTAU voicebanks.
package voicebank

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/SladkyCitron/gotau/voicebank/otoini"
	"github.com/SladkyCitron/gotau/voicebank/prefixmap"
	"golang.org/x/text/encoding"
)

// Voicebank represents an UTAU voicebank.
type Voicebank struct {
	// InstallInfo is the voicebank's install information.
	// It is only valid if the voicebank is an installer voicebank.
	InstallInfo *InstallInfo

	// CharacterInfo is the voicebank's character information.
	// It is only valid if the character.txt file is present.
	CharacterInfo *CharacterInfo

	// Readme is the voicebank's readme document.
	// It is only valid if a README file (or similar) is present.
	Readme string

	// Oto is the voicebank's oto.ini configuration.
	Oto otoini.Oto

	// PrefixMap is the voicebank's prefix.map configuration.
	// It is only valid if the prefix.map file is present.
	PrefixMap prefixmap.PrefixMap

	fsys fs.FS
}

type voicebankConfig struct {
	fileEncoding encoding.Encoding
	decodeAssets bool
	strict       bool
}

// using a "universal" Option type here instead of something like OpenOption just in case
// if we want to add more functions beyond just reading voicebanks in the future

// Option represents an option for passing into voicebank-related functions and methods.
type Option func(*voicebankConfig)

// WithFileEncoding specifies the character encoding to use when reading or writing voicebanks.
func WithFileEncoding(encoding encoding.Encoding) Option {
	return func(cfg *voicebankConfig) {
		cfg.fileEncoding = encoding
	}
}

// WithDecodeAssets specifies whether to automatically decode assets (e.g. audio, images) when reading voicebanks.
func WithDecodeAssets(decodeAssets bool) Option {
	return func(cfg *voicebankConfig) {
		cfg.decodeAssets = decodeAssets
	}
}

// WithStrict specifies whether to fail on non-fatal errors.
func WithStrict(strict bool) Option {
	return func(cfg *voicebankConfig) {
		cfg.strict = strict
	}
}

// Open opens an UTAU voicebank from the given filesystem.
func Open(fsys fs.FS, opts ...Option) (*Voicebank, error) {
	cfg := &voicebankConfig{
		fileEncoding: encoding.Nop,
		decodeAssets: true,
		strict:       false,
	}

	for _, opt := range opts {
		opt(cfg)
	}

	if fileExists(fsys, "install.txt") {
		info, err := parseInstallInfo(fsys, cfg.fileEncoding)
		if err != nil {
			return nil, fmt.Errorf("voicebank: failed to parse install.txt: %w", err)
		}

		vbFsys, err := fs.Sub(fsys, info.ContentsDir)
		if err != nil {
			return nil, fmt.Errorf("voicebank: failed to access voicebank directory %q: %w", info.ContentsDir, err)
		}

		vb, err := openNonInstaller(vbFsys, cfg)
		if err != nil {
			return nil, err
		}
		vb.InstallInfo = info

		return vb, nil
	}
	return openNonInstaller(fsys, cfg)
}

func openNonInstaller(fsys fs.FS, cfg *voicebankConfig) (*Voicebank, error) {
	vb := &Voicebank{fsys: fsys}

	// character.txt
	if fileExists(fsys, "character.txt") {
		charInfo, err := parseCharacterInfo(fsys, cfg)
		if err != nil {
			return nil, fmt.Errorf("voicebank: failed to parse character.txt: %w", err)
		}
		vb.CharacterInfo = charInfo
	}

	// README
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil // do nothing
		}
		if strings.Contains(strings.ToLower(d.Name()), "readme") {
			readme, err := fs.ReadFile(fsys, path)
			if err != nil {
				return err
			}
			decoded, err := cfg.fileEncoding.NewDecoder().Bytes(readme)
			if err != nil {
				return err
			}
			vb.Readme = normalizeCRLF(string(decoded))
			return fs.SkipAll // stop after first readme found
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("voicebank: failed to access readme file: %w", err)
	}

	// oto.ini
	// Parse all oto.ini files found
	err = fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.EqualFold(d.Name(), "oto.ini") {
			oto, err := parseOtoIni(fsys, path, cfg.fileEncoding)
			if err != nil {
				return fmt.Errorf("failed to parse oto.ini file: %w", err)
			}
			vb.Oto = append(vb.Oto, oto...)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("voicebank: failed to access oto.ini files: %w", err)
	}

	// prefix.map
	if fileExists(fsys, "prefix.map") {
		b, err := fs.ReadFile(fsys, "prefix.map")
		if err != nil {
			return nil, fmt.Errorf("voicebank: failed to open prefix.map: %w", err)
		}

		pm, err := prefixmap.Parse(b, prefixmap.WithEncoding(cfg.fileEncoding))
		if err != nil {
			return nil, fmt.Errorf("voicebank: failed to parse prefix.map: %w", err)
		}

		vb.PrefixMap = pm
	}

	return vb, nil
}

func parseOtoIni(fsys fs.FS, _path string, enc encoding.Encoding) (otoini.Oto, error) {
	b, err := fs.ReadFile(fsys, _path)
	if err != nil {
		return nil, err
	}

	oto, err := otoini.Parse(b, otoini.WithEncoding(enc), otoini.WithDirectory(path.Dir(_path)))
	if err != nil {
		return nil, err
	}

	return oto, nil
}

func fileExists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}

func normalizeCRLF(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// FS returns the voicebank's filesystem.
func (vb *Voicebank) FS() fs.FS {
	return vb.fsys
}
