package espeak

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"pehli-saans/backend/internal/speech"
)

// TestHelperProcess stands in for espeak-ng: it checks its arguments, reads
// the text from stdin and writes a WAV with unset size fields, as eSpeak NG
// does when streaming to stdout.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("ESPEAK_HELPER") != "1" {
		return
	}
	args := os.Args[len(os.Args)-5:]
	text, _ := io.ReadAll(os.Stdin)
	if args[0] != "--stdout" || args[1] != "-v" || args[2] != "hi" || string(text) != "बेड 3" {
		fmt.Fprintf(os.Stderr, "unexpected invocation %v %q", args, text)
		os.Exit(2)
	}
	b := make([]byte, 44+2205)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], 0xFFFFFFFF)
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 22050)
	binary.LittleEndian.PutUint32(b[28:], 44100)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], 0xFFFFFFFF)
	_, _ = os.Stdout.Write(b)
	os.Exit(0)
}

func helperScript(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the espeak-ng stand-in is a POSIX shell script; CI runs this on Linux")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := t.TempDir() + "/espeak-ng"
	body := fmt.Sprintf("#!/bin/sh\nESPEAK_HELPER=1 exec %q -test.run=TestHelperProcess -- \"$@\"\n", exe)
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return script
}

func TestSynthesizeRepairsStreamingWAV(t *testing.T) {
	e := New(helperScript(t), 5*time.Second)
	audio, err := e.Synthesize(context.Background(), "बेड 3", "hi-IN")
	if err != nil {
		t.Fatal(err)
	}
	info, err := speech.InspectWAV(audio)
	if err != nil || info.Seconds != 0.05 || binary.LittleEndian.Uint32(audio[4:]) != uint32(len(audio)-8) {
		t.Fatalf("WAV not repaired: %+v %v", info, err)
	}
	if !e.Healthy(context.Background()) {
		t.Fatal("helper should be healthy")
	}
}

func TestFailuresAndGuards(t *testing.T) {
	e := New("/nonexistent/espeak-ng", time.Second)
	if _, err := e.Synthesize(context.Background(), "x", "hi-IN"); err == nil {
		t.Fatal("missing binary must fail")
	}
	if e.Healthy(context.Background()) {
		t.Fatal("missing binary reported healthy")
	}
	if _, err := e.Synthesize(context.Background(), "x", "fr-FR"); err == nil {
		t.Fatal("accepted unsupported locale")
	}
}

// TestRealEspeak runs only where espeak-ng is installed.
func TestRealEspeak(t *testing.T) {
	path, err := exec.LookPath("espeak-ng")
	if err != nil {
		t.Skip("espeak-ng not installed")
	}
	audio, err := New(path, 10*time.Second).Synthesize(context.Background(), "बेड तीन", "hi-IN")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := speech.InspectWAV(audio); err != nil || info.Seconds < 0.3 {
		t.Fatalf("unexpected real output: %+v %v", info, err)
	}
}
