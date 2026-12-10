package voicebank

import (
	"fmt"
	"io/fs"

	"github.com/SladkyCitron/gotau/internal/ini"
	"golang.org/x/text/encoding"
)

// InstallInfo represents metadata about installer voicebanks (i.e. install.txt).
type InstallInfo struct {
	// Type specifies the installer type (e.g. voiceset).
	Type string

	// Folder specifies the target directory where the voicebank will be installed,
	// i.e., the folder name that will appear inside UTAU's `voice/` directory.
	Folder string

	// ContentsDir specifies the source directory where the actual voicebank files are located.
	ContentsDir string

	// Description is a human-readable description or name of the voicebank.
	// This is shown in classic UTAU's installer dialog. Optional.
	Description string
}

func parseInstallInfo(fsys fs.FS, enc encoding.Encoding) (*InstallInfo, error) {
	data, err := fs.ReadFile(fsys, "install.txt")
	if err != nil {
		return nil, err
	}

	newData, err := enc.NewDecoder().Bytes(data)
	if err != nil {
		return nil, fmt.Errorf("failed to decode install.txt: %w", err)
	}

	iniDoc, err := ini.Parse(newData)
	if err != nil {
		return nil, fmt.Errorf("failed to parse install.txt: %w", err)
	}

	description := ""
	if entry := iniDoc.GetDefaultSection().Get("description"); entry != nil {
		description = entry.Value
	}

	return &InstallInfo{
		Type:        iniDoc.GetDefaultSection().Get("type").Value,
		Folder:      iniDoc.GetDefaultSection().Get("folder").Value,
		ContentsDir: iniDoc.GetDefaultSection().Get("contentsdir").Value,
		Description: description,
	}, nil
}
