package voicebank_test

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/SladkyCitron/gotau/pitch"
	"github.com/SladkyCitron/gotau/voicebank"
	"github.com/SladkyCitron/gotau/voicebank/otoini"
	"github.com/SladkyCitron/gotau/voicebank/prefixmap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_NonInstaller(t *testing.T) {
	fsys := fstest.MapFS{
		"character.txt": &fstest.MapFile{
			Data: []byte("name=Test Voice\r\nauthor=Test Author\r\nweb=https://example.com\r\ncustom metadata\r\n"),
		},
		"README.md": &fstest.MapFile{
			Data: []byte("line one\r\nline two\rline three\n"),
		},
		"oto.ini": &fstest.MapFile{
			Data: []byte("a.wav=あ,1,2,-3,4,5\n"),
		},
		"sub/OTO.INI": &fstest.MapFile{
			Data: []byte("b.wav=い,6,7,8,9,10\n"),
		},
		"prefix.map": &fstest.MapFile{
			Data: []byte("C4\t_\t+\n"),
		},
	}

	vb, err := voicebank.Open(fsys, voicebank.WithDecodeAssets(false))
	require.NoError(t, err)

	if assert.NotNil(t, vb.CharacterInfo) {
		assert.Equal(t, "Test Voice", vb.CharacterInfo.Name)
		assert.Equal(t, "Test Author", vb.CharacterInfo.Author)
		assert.Equal(t, "https://example.com", vb.CharacterInfo.Website)
		assert.Equal(t, "custom metadata\n", vb.CharacterInfo.Extra)
	}
	assert.Equal(t, "line one\nline two\nline three\n", vb.Readme)
	assert.Equal(t, otoini.Oto{
		{Filename: "a.wav", Directory: ".", Alias: "あ", Offset: 1, Consonant: 2, Cutoff: -3, Preutterance: 4, Overlap: 5},
		{Filename: "b.wav", Directory: "sub", Alias: "い", Offset: 6, Consonant: 7, Cutoff: 8, Preutterance: 9, Overlap: 10},
	}, vb.Oto)

	note, err := pitch.ParseNote("C4")
	require.NoError(t, err)
	assert.Equal(t, prefixmap.PrefixMap{
		note: {Prefix: "_", Suffix: "+"},
	}, vb.PrefixMap)

	readme, err := fs.ReadFile(vb.FS(), "README.md")
	assert.NoError(t, err)
	assert.Equal(t, []byte("line one\r\nline two\rline three\n"), readme)
}

func TestOpen_Installer(t *testing.T) {
	fsys := fstest.MapFS{
		"install.txt": &fstest.MapFile{
			Data: []byte("type=voiceset\nfolder=MyVoice\ncontentsdir=contents\ndescription=Test voicebank\n"),
		},
		"contents/character.txt": &fstest.MapFile{
			Data: []byte("name=Installer Voice\n"),
		},
		"contents/oto.ini": &fstest.MapFile{
			Data: []byte("a.wav=あ,0,100,-50,20,5\n"),
		},
	}

	vb, err := voicebank.Open(fsys)
	require.NoError(t, err)
	if assert.NotNil(t, vb.InstallInfo) {
		assert.Equal(t, "voiceset", vb.InstallInfo.Type)
		assert.Equal(t, "MyVoice", vb.InstallInfo.Folder)
		assert.Equal(t, "contents", vb.InstallInfo.ContentsDir)
		assert.Equal(t, "Test voicebank", vb.InstallInfo.Description)
	}
	if assert.NotNil(t, vb.CharacterInfo) {
		assert.Equal(t, "Installer Voice", vb.CharacterInfo.Name)
	}
	assert.Equal(t, otoini.Oto{
		{Filename: "a.wav", Directory: ".", Alias: "あ", Offset: 0, Consonant: 100, Cutoff: -50, Preutterance: 20, Overlap: 5},
	}, vb.Oto)

	_, err = fs.Stat(vb.FS(), "character.txt")
	assert.NoError(t, err)
	_, err = fs.Stat(vb.FS(), "install.txt")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestOpen_CharacterAssetOptions(t *testing.T) {
	fsys := fstest.MapFS{
		"character.txt": &fstest.MapFile{
			Data: []byte("image=assets\\missing.png\n"),
		},
	}

	vb, err := voicebank.Open(fsys)
	require.NoError(t, err)
	if assert.NotNil(t, vb.CharacterInfo) && assert.NotNil(t, vb.CharacterInfo.Image) {
		assert.Equal(t, "assets/missing.png", vb.CharacterInfo.Image.Path)
		assert.Nil(t, vb.CharacterInfo.Image.Image)
	}

	_, err = voicebank.Open(fsys, voicebank.WithStrict(true))
	assert.ErrorContains(t, err, "failed to decode character image")

	vb, err = voicebank.Open(fsys, voicebank.WithStrict(true), voicebank.WithDecodeAssets(false))
	if assert.NoError(t, err) && assert.NotNil(t, vb.CharacterInfo) && assert.NotNil(t, vb.CharacterInfo.Image) {
		assert.Nil(t, vb.CharacterInfo.Image.Image)
	}
}

func TestOpen_InvalidOtoEntry(t *testing.T) {
	fsys := fstest.MapFS{
		"oto.ini": &fstest.MapFile{
			Data: []byte("a.wav=あ,0\n"),
		},
	}

	_, err := voicebank.Open(fsys)
	assert.ErrorContains(t, err, "expected 6 values, got 2")
}
