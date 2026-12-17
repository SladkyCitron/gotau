package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"runtime/pprof"
	"time"

	"github.com/SladkyCitron/gotau"
	"github.com/SladkyCitron/resona/afmt"
	"github.com/SladkyCitron/resona/aio"
	"github.com/SladkyCitron/resona/codec/wav"
	"github.com/SladkyCitron/resona/freq"

	"github.com/SladkyCitron/gotau/cache/diskcache"
	external_cat "github.com/SladkyCitron/gotau/concat/external"
	"github.com/SladkyCitron/gotau/phonemizer"
	"github.com/SladkyCitron/gotau/resampler/external"
	"github.com/SladkyCitron/gotau/sequence"
	"github.com/SladkyCitron/gotau/sequence/ust"
	"github.com/SladkyCitron/gotau/voicebank"
	"golang.org/x/text/encoding/japanese"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintf(os.Stderr, "Usage: %s voicebank.zip song.ust output.wav", os.Args[0])
		os.Exit(1)
	}

	f, _ := os.Create("cpu.prof")
	_ = pprof.StartCPUProfile(f)
	defer func() {
		pprof.StopCPUProfile()
		_ = f.Close()
	}()

	before := time.Now()

	println("loading voicebank")

	/*
		zr, err := zip.OpenReader(os.Args[1], encoding.Nop)
		if err != nil {
			panic(err)
		}
		defer func() {
			if err := zr.Close(); err != nil {
				panic(err)
			}
		}()
	*/
	zr := os.DirFS(os.Args[1])

	vb, err := voicebank.Open(zr, voicebank.WithFileEncoding(japanese.ShiftJIS), voicebank.WithDecodeAssets(true))
	if err != nil {
		panic(err)
	}

	println("loading UST")

	inFile, err := os.ReadFile(os.Args[2])
	if err != nil {
		panic(err)
	}

	ustFile, err := ust.Parse(inFile)
	if err != nil {
		panic(err)
	}

	println("compiling UST")
	seq, err := ustFile.Sequence()
	if err != nil {
		panic(err)
	}

	println("loading synth")
	res := external.New("straycat-rs", ".sc", afmt.SampleFormat{16, afmt.SampleEncodingInt, binary.LittleEndian})
	res.ConfigureCmd = func(cmd *exec.Cmd) {
		//cmd.Stdout = os.Stdout
		//cmd.Stderr = os.Stderr
	}
	cat := external_cat.New("wavtool-yawu", afmt.SampleFormat{16, afmt.SampleEncodingInt, binary.LittleEndian})
	cat.ConfigureCmd = func(cmd *exec.Cmd) {
		//cmd.Stdout = os.Stdout
		//cmd.Stderr = os.Stderr
	}
	cacheDir, _ := diskcache.Dir(gotau.ResamplerDiskCacheDir)
	synth := gotau.NewSynth(gotau.SynthConfig{
		SampleRate:            44100,
		Voicebank:             vb,
		Resampler:             res,
		Concatenator:          cat,
		Phonemizer:            &phonemizer.Default{},
		ResamplerCache:        diskcache.New(cacheDir, gotau.ResamplerDiskCacheExt),
		DefaultResamplerFlags: sequence.MustParseFlags("g0B0H0P86"),
	})
	synth.EnqueueSequence(seq)

	outFile, err := os.Create(os.Args[3])
	if err != nil {
		panic(err)
	}

	enc, err := wav.NewEncoder(outFile, afmt.Format{44100 * freq.Hertz, 1}, afmt.SampleFormat{16, afmt.SampleEncodingInt, binary.LittleEndian}, wav.FormatInt)
	if err != nil {
		panic(err)
	}

	println("rendering")
	if _, err := aio.Copy(enc, synth); err != nil {
		panic(err)
	}

	if err := enc.Close(); err != nil {
		panic(err)
	}

	if err := outFile.Close(); err != nil {
		panic(err)
	}

	fmt.Printf("Done!\nTook %s\n", time.Since(before).String())
}
