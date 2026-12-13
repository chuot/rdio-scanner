// Copyright (C) 2019-2026 Chrystian Huot <chrystian.huot@saubeo.solutions>
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>

package ffmpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
)

// recordedRecording is one second of a 440 Hz tone in the wav the recording
// tools write: a tone rather than silence, because the loudness filters
// measure whatever they are handed.
func recordedRecording(t *testing.T) []byte {
	t.Helper()

	const (
		samples   = 8000
		rate      = 8000
		amplitude = 12000
	)

	body := make([]byte, samples*2)

	for i := 0; i < samples; i++ {
		sample := int16(amplitude * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		binary.LittleEndian.PutUint16(body[i*2:], uint16(sample))
	}

	wav := bytes.NewBuffer([]byte(nil))

	wav.WriteString("RIFF")
	writeUint32(wav, uint32(36+len(body)))
	wav.WriteString("WAVE")

	wav.WriteString("fmt ")
	writeUint32(wav, 16)
	writeUint16(wav, 1) // PCM
	writeUint16(wav, 1) // one channel
	writeUint32(wav, rate)
	writeUint32(wav, rate*2)
	writeUint16(wav, 2) // one sample frame
	writeUint16(wav, 16)

	wav.WriteString("data")
	writeUint32(wav, uint32(len(body)))
	wav.Write(body)

	return wav.Bytes()
}

func writeUint32(out *bytes.Buffer, v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	out.Write(b[:])
}

func writeUint16(out *bytes.Buffer, v uint16) {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	out.Write(b[:])
}

// installedConverter is the converter a deployment with ffmpeg gets, built
// over the real binary.

// TestAMissingConverterIsReportedOncePerServerRun is what a deployment
// without ffmpeg sees: one warning line, and then every recording stored as
// it arrived.
func TestAMissingConverterIsReportedOncePerServerRun(t *testing.T) {
	converter := &Converter{}

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	converted, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)

	if err == nil || !strings.Contains(err.Error(), "ffmpeg is not available") {
		t.Fatalf("Convert = %v, want the reason no conversion happened", err)
	}

	if !bytes.Equal(converted.Data, in.Data) || converted.Filename != "call.wav" {
		t.Errorf("the recording is presented as %q, want the original kept when nothing converted it", converted.Filename)
	}

	converted, err = converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)

	if err != nil {
		t.Errorf("the second Convert = %v, want the silence the legacy keeps after the one warning it writes", err)
	}

	if !bytes.Equal(converted.Data, in.Data) {
		t.Errorf("the recording was changed by a converter that is not installed")
	}
}

// TestTheDisabledLevelIsSilentEvenWithoutAConverter pins the order the legacy checks in: a
// deployment that has turned conversion off never hears about the missing converter at all.

// TestTheDisabledLevelIsSilentEvenWithoutAConverter pins the order the legacy checks in: a
// deployment that has turned conversion off never hears about the missing converter at all.
func TestTheDisabledLevelIsSilentEvenWithoutAConverter(t *testing.T) {
	converter := &Converter{}

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	if _, err := converter.Convert(context.Background(), in, domain.AudioConversionDisabled, nil); err != nil {
		t.Errorf("Convert = %v, want nothing said about a converter this deployment does not need", err)
	}
}

// TestTheLoudnormProbeReadsTheFilterListTheCapturedReleasesPrint: the
// loudness filters are decided by the filter list the program itself prints,
// and the fixtures below are the real filter lists of the releases named,
// in the flag-column shape each release prints.
func TestTheLoudnormProbeReadsTheFilterListTheCapturedReleasesPrint(t *testing.T) {
	cases := []struct {
		name    string
		filters string
		want    bool
	}{
		{name: "the 4.3 release that introduced the filter", filters: filters43, want: true},
		{name: "the 4.10 release the version string misread", filters: filters410, want: true},
		{name: "the 10.0 release the version string misread", filters: filters100, want: true},
		{name: "a tagged N-build", filters: filtersN7, want: true},
		{name: "a git build", filters: filtersGit, want: true},
		{name: "the release before the filter existed", filters: filters32, want: false},
		{name: "a probe that printed nothing", filters: "", want: false},
		{name: "a probe that printed noise", filters: "Abnormal exit at startup\nsee /usr/share/doc/ffmpeg\n", want: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := hasLoudnorm(c.filters); got != c.want {
				t.Errorf("hasLoudnorm of the %s filter list = %v, want %v", c.name, got, c.want)
			}
		})
	}
}

// The captured `ffmpeg -hide_banner -filters` outputs, one per release
// named.

const filters32 = `Filters:
  T.. = Timeline support
  .S. = Slice threading
  ..C = Command support
  A = Audio input/output
  V = Video input/output
  N = Dynamic number and/or type of input/output
  | = Source or sink filter
 T.. abuffer            0->1-...     Buffer audio source
 .. anexamplifier      1->1         Amplify audio with a certain factor.
 .. volume             1->1         Gain control for audio.
`

const filters43 = `Filters:
  T.. = Timeline support
  .S. = Slice threading
  ..C = Command support
  A = Audio input/output
  V = Video input/output
  N = Dynamic number and/or type of input/output
  | = Source or sink filter
 T.. abuffer            0->1-...     Buffer audio source
 .. anexamplifier      1->1         Amplify audio with a certain factor.
 .. loudnorm           1->1         EBU R128 loudness normalization
 .. volume             1->1         Gain control for audio.
`

const filters410 = `Filters:
  T.. = Timeline support
  .S. = Slice threading
  ..C = Command support
  A = Audio input/output
  V = Video input/output
  N = Dynamic number and/or type of input/output
  | = Source or sink filter
 T.. abuffer            0->1-...     Buffer audio source
 .. loudnorm           1->1         EBU R128 loudness normalization
 .. volume             1->1         Gain control for audio.
`

const filters100 = `Filters:
  T.. = Timeline support
  .S. = Slice threading
  A = Audio input/output
  V = Video input/output
  N = Dynamic number and/or type of input/output
  | = Source or sink filter
 TS aap               AA->A      Apply Affine Projection algorithm to first audio stream.
 .. loudnorm          A->A       EBU R128 loudness normalization
 .. volume            1->1       Gain control for audio.
`

const filtersN7 = `Filters:
  T.. = Timeline support
  .S. = Slice threading
  A = Audio input/output
  V = Video input/output
  N = Dynamic number and/or type of input/output
  | = Source or sink filter
 .. loudnorm          A->A       EBU R128 loudness normalization
 .. volume            1->1       Gain control for audio.
`

const filtersGit = `Filters:
  T.. = Timeline support
  .S. = Slice threading
  A = Audio input/output
  V = Video input/output
  N = Dynamic number and/or type of input/output
  | = Source or sink filter
 .. loudnorm          A->A       EBU R128 loudness normalization
 .. volume            1->1       Gain control for audio.
`

// The filter list a program the tests are given answers its probe with: the
// loudnorm line in the form the releases from 4.3 on print it.
const filtersWithLoudnorm = filters43

// The filter list without it, in the 3.x form.
const filtersWithoutLoudnorm = filters32

// aProgramIsGiven writes a program the test controls and returns its path:
// it answers the filter probe with the filter list it was given and converts
// by saying who it is.
func aProgramIsGiven(t *testing.T, filters string) string {
	t.Helper()

	dir := t.TempDir()

	path := filepath.Join(dir, "ffmpeg")
	filtersFile := filepath.Join(dir, "filters")

	if err := os.WriteFile(filtersFile, []byte(filters), 0644); err != nil {
		t.Fatalf("the test cannot write the filter list it was given: %v", err)
	}

	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-filters\" ]; then\n" +
		"    cat \"" + filtersFile + "\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"cat > /dev/null\n" +
		"printf 'converted by the program the server was given'\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program it was given: %v", err)
	}

	return path
}

func TestTheConverterRunsTheProgramItWasGiven(t *testing.T) {
	converter := NewAt(aProgramIsGiven(t, filtersWithLoudnorm))

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	converted, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err != nil {
		t.Fatalf("the converter refused a recording: %v", err)
	}

	if string(converted.Data) != "converted by the program the server was given" {
		t.Errorf("the recording was converted by something other than the program the converter was given: %q", string(converted.Data))
	}
}

// A server whose bundled program could not be written out, or whose data directory will not hold an
// executable, is a server with no converter: the recording is kept and the reason is said once.
func TestTheConverterReportsAProgramItWasGivenThatIsNotThere(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "ffmpeg-9.0.2")

	converter := NewAt(missing)

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	converted, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err == nil {
		t.Fatal("a converter given a program that is not there reported no failure")
	}

	if string(converted.Data) != string(in.Data) {
		t.Error("the recording was changed even though there was no program to convert it")
	}

	if _, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil); err != nil {
		t.Errorf("the missing converter was reported a second time: %v", err)
	}
}

// The filter list the given program prints decides whether the loudness
// filters are used.
func TestTheConverterAsksTheProgramItWasGivenWhichFiltersItHas(t *testing.T) {
	without := NewAt(aProgramIsGiven(t, filtersWithoutLoudnorm))

	if without.loudnorm {
		t.Error("a program whose filter list names no loudnorm was taken for one that has the loudness filters")
	}

	with := NewAt(aProgramIsGiven(t, filtersWithLoudnorm))

	if !with.loudnorm {
		t.Error("a program whose filter list names loudnorm was taken for one that does not have the loudness filters")
	}
}

// aProgramThatFailsWith writes a program that answers the filter probe with
// a filter list and fails with the given transcript on stderr.
func aProgramThatFailsWith(t *testing.T, transcript string) string {
	t.Helper()

	dir := t.TempDir()

	path := filepath.Join(dir, "ffmpeg")
	filtersFile := filepath.Join(dir, "filters")

	if err := os.WriteFile(filtersFile, []byte(filtersWithLoudnorm), 0644); err != nil {
		t.Fatalf("the test cannot write the filter list it was given: %v", err)
	}

	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-filters\" ]; then\n" +
		"    cat \"" + filtersFile + "\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"cat > /dev/null\n" +
		"printf '" + transcript + "' >&2\n" +
		"exit 1\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program it was given: %v", err)
	}

	return path
}

// TestAProgramWhoseFilterProbeFailsIsReportedAsNoConverterOnce: the filter
// probe is the converter's availability probe, and a program that cannot
// answer it is a converter this server does not have.
func TestAProgramWhoseFilterProbeFailsIsReportedAsNoConverterOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ffmpeg")

	script := "#!/bin/sh\n" +
		"printf 'ffmpeg: the filter probe exploded\n' >&2\n" +
		"exit 1\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program it was given: %v", err)
	}

	converter := NewAt(path)

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	converted, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err == nil {
		t.Fatal("a program whose filter probe failed reported no failure")
	}

	if !strings.Contains(err.Error(), "ffmpeg is not available") {
		t.Errorf("the failure = %q, want the missing-converter report: a converter that cannot say what filters it has is a converter this server does not have", err)
	}

	if string(converted.Data) != string(in.Data) {
		t.Error("the recording was changed even though the probe said there is no converter")
	}

	if _, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil); err != nil {
		t.Errorf("the failed probe was reported a second time: %v", err)
	}
}

// TestTheConverterReportsAFailingProgramShortAndQuiet: ffmpeg's stderr on a
// failure is written into the server's log line, and the report keeps the last
// 512 bytes and nothing that can forge a log entry.
func TestTheConverterReportsAFailingProgramShortAndQuiet(t *testing.T) {
	flood := strings.Repeat("x", 2000) + "\\nsecond\\nline\\t\\033[31mred\\033[0m\\n"

	converter := NewAt(aProgramThatFailsWith(t, flood))

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	_, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err == nil {
		t.Fatal("a failing conversion program reported no failure")
	}

	message := err.Error()

	if strings.ContainsAny(message, "\n\r\t\x1b") {
		t.Errorf("the failure report = %q, want no newlines, tabs, or escapes: it is one log line", message)
	}

	if len(message) > len("ffmpeg: ")+512 {
		t.Errorf("the failure report = %d bytes, want at most 512 after the prefix: %q",
			len(message), message[:min(len(message), 80)])
	}
}

// theTranscriptOfARefusedRecording is what a real ffmpeg says when it is handed
// a body that is not audio: its own banner first, then the reason it refused.
// Shortened where ffmpeg lists its build configuration and its libraries; the
// banner alone is already more than the report's whole budget.
const theTranscriptOfARefusedRecording = `ffmpeg version 8.0.1-3ubuntu2 Copyright (c) 2000-2025 the FFmpeg developers
  built with gcc 15 (Ubuntu 15.2.0-13ubuntu3)
  configuration: --prefix=/usr --extra-version=3ubuntu2 --toolchain=hardened --libdir=/usr/lib/x86_64-linux-gnu --incdir=/usr/include/x86_64-linux-gnu --arch=amd64 --enable-gpl --disable-stripping --enable-gnutls --enable-libaom --enable-libass --enable-libmp3lame --enable-libopus --enable-libspeex --enable-libvorbis --enable-libvpx --enable-libx264 --enable-libx265 --enable-shared
  libavutil      60.  8.100 / 60.  8.100
  libavcodec     62. 11.100 / 62. 11.100
  libavformat    62.  3.100 / 62.  3.100
  libavdevice    62.  1.100 / 62.  1.100
  libavfilter    11.  4.100 / 11.  4.100
  libswscale      9.  1.100 /  9.  1.100
  libswresample   6.  1.100 /  6.  1.100
[in#0 @ 0x587e61e98c80] Error opening input: Invalid data found when processing input
Error opening input file -.
Error opening input files: Invalid data found when processing input
`

// aProgramThatRefusesTheRecording writes a program that refuses every recording
// the way a real ffmpeg does: it prints the given transcript on its standard
// error and exits 1. The transcript travels through a file, so nothing about its
// shape is flattened on the way to the converter.
func aProgramThatRefusesTheRecording(t *testing.T, transcript string) string {
	t.Helper()

	dir := t.TempDir()

	path := filepath.Join(dir, "ffmpeg")
	filtersFile := filepath.Join(dir, "filters")
	transcriptFile := filepath.Join(dir, "transcript")

	if err := os.WriteFile(filtersFile, []byte(filtersWithLoudnorm), 0644); err != nil {
		t.Fatalf("the test cannot write the filter list it was given: %v", err)
	}

	if err := os.WriteFile(transcriptFile, []byte(transcript), 0644); err != nil {
		t.Fatalf("the test cannot write the transcript it was given: %v", err)
	}

	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-filters\" ]; then\n" +
		"    cat \"" + filtersFile + "\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"cat > /dev/null\n" +
		"cat \"" + transcriptFile + "\" >&2\n" +
		"exit 1\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program it was given: %v", err)
	}

	return path
}

// TestTheConverterReportsWhyTheProgramRefusedTheRecording: the reason a
// recording was refused is what an administrator reads in order to fix the
// recording tool that wrote it. A refusal spends its report on the program's
// banner before it says anything, and the report is the length of that banner:
// what reaches the log has to be the reason.
func TestTheConverterReportsWhyTheProgramRefusedTheRecording(t *testing.T) {
	converter := NewAt(aProgramThatRefusesTheRecording(t, theTranscriptOfARefusedRecording))

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: []byte("this is not audio at all")}

	_, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err == nil {
		t.Fatal("a program that refused the recording reported nothing")
	}

	message := err.Error()
	report := message[:min(len(message), 90)]

	if !strings.Contains(message, "Invalid data found when processing input") {
		t.Errorf("the failure report = %q, want the reason the program gave for refusing the recording", report)
	}

	if strings.Contains(message, "built with gcc") {
		t.Errorf("the failure report = %q, want the program's build settings left out of the report: the reason has to fit in it", report)
	}
}

// TestTheDateTagOfACallStampedByTheClockNamesOnlyTheInstant: the directory watch
// stamps a call its mask names no instant for with the moment it read the file, and
// that moment carries a reading of the server's own monotonic clock. The tag
// written into the stored recording names when the call happened, and nothing of
// the server that wrote it: the recording outlives the process by years.
func TestTheDateTagOfACallStampedByTheClockNamesOnlyTheInstant(t *testing.T) {
	stamped := time.Now()

	args := Arguments(domain.AudioConversionEnabled, &ports.AudioMetadata{Date: stamped}, false)

	date := ""

	for i, arg := range args {
		if arg == "-metadata" && i+1 < len(args) && strings.HasPrefix(args[i+1], "date=") {
			date = strings.TrimPrefix(args[i+1], "date=")
		}
	}

	if date == "" {
		t.Fatal("the program is given no date tag for a call that has a moment")
	}

	if strings.Contains(date, " m=") {
		t.Errorf("the date tag = %q, want only the instant the call happened: the reading of the server's own clock is debug, and it is written into a file that outlives the server", date)
	}
}

// TestTheConverterAsksForTheAudioStreamAndNothingElse is the whole argument list
// the program is given: the recording arrives on the pipe, the container's video
// stream is set aside because this build compiles no video encoder, the first
// audio stream is named so that the stored recording is this server's choice and
// not ffmpeg's choice of the best stream it can find, and the tags, filters and
// output switches follow in the order the stored recording is built from them.
func TestTheConverterAsksForTheAudioStreamAndNothingElse(t *testing.T) {
	tags := &ports.AudioMetadata{
		Album:  "Ground",
		Artist: "Car 4",
		Date:   time.Date(2026, 10, 6, 16, 0, 0, 0, time.UTC),
		Genre:  "Dispatch",
		Title:  "Dispatch 1",
	}

	levels := []struct {
		name     string
		mode     uint
		loudnorm bool
		filter   string
	}{
		{"the level that runs no filter", domain.AudioConversionEnabled, false, ""},
		{"the plain level", domain.AudioConversionEnabled, true, ""},
		{"the norm level", domain.AudioConversionEnabledNorm, true, "apad=whole_dur=3s,loudnorm"},
		{"the loudnorm level", domain.AudioConversionEnabledLoudNorm, true, "apad=whole_dur=3s,loudnorm=I=-16:TP=-1.5:LRA=11"},
	}

	for _, level := range levels {
		for _, call := range []struct {
			name     string
			metadata *ports.AudioMetadata
		}{
			{"a call on a talkgroup with a tag", tags},
			{"a call on a talkgroup with no tag", nil},
		} {
			want := []string{"-i", "-", "-vn", "-map", "0:a:0", "-map_metadata", "-1"}

			if call.metadata != nil {
				want = append(want,
					"-metadata", fmt.Sprintf("album=%v", call.metadata.Album),
					"-metadata", fmt.Sprintf("artist=%v", call.metadata.Artist),
					"-metadata", fmt.Sprintf("date=%v", call.metadata.Date),
					"-metadata", fmt.Sprintf("genre=%v", call.metadata.Genre),
					"-metadata", fmt.Sprintf("title=%v", call.metadata.Title),
				)
			}

			if level.filter != "" {
				want = append(want, "-af", level.filter)
			}

			want = append(want,
				"-c:a", "aac",
				"-b:a", "32k",
				"-movflags", "frag_keyframe+empty_moov",
				"-f", "ipod",
				"-",
			)

			got := Arguments(level.mode, call.metadata, level.loudnorm)

			if !slices.Equal(got, want) {
				t.Errorf("%s for %s: the program is given %q, want the recording read from the pipe with its video stream set aside and its first audio stream named, and nothing else moved", level.name, call.name, got)
			}
		}
	}
}

// aProgramThatConvertsWithProgress writes a program that converts by
// echoing a fixed body and says the given progress lines on its standard
// error.
func aProgramThatConvertsWithProgress(t *testing.T, progress string) string {
	t.Helper()

	dir := t.TempDir()

	path := filepath.Join(dir, "ffmpeg")
	filtersFile := filepath.Join(dir, "filters")
	progressFile := filepath.Join(dir, "progress")

	if err := os.WriteFile(filtersFile, []byte(filtersWithLoudnorm), 0644); err != nil {
		t.Fatalf("the test cannot write the filter list: %v", err)
	}

	if err := os.WriteFile(progressFile, []byte(progress), 0644); err != nil {
		t.Fatalf("the test cannot write the progress lines: %v", err)
	}

	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-filters\" ]; then\n" +
		"    cat \"" + filtersFile + "\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"cat > /dev/null\n" +
		"cat \"" + progressFile + "\" >&2\n" +
		"printf 'the converted recording'\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program: %v", err)
	}

	return path
}

// The progress lines ffmpeg writes while it converts name the running time
// of the recording it is writing; the last one is the length of the whole
// file, read off the output the converter already captures.
func TestTheConverterReportsTheLengthTheProgramStatedLast(t *testing.T) {
	converter := NewAt(aProgramThatConvertsWithProgress(t,
		"size=       1kB time=00:00:01.02 bitrate=   6.7kbits/s speed=0.31x\n"+
			"size=       4kB time=00:00:03.01 bitrate=  10.8kbits/s speed=0.42x\n"+
			"video:0kB audio:3kB subtitle:0kB other streams:0kB global headers:0kB muxing overhead: 33.021059%\n",
	))

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	converted, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err != nil {
		t.Fatalf("the converter refused a recording: %v", err)
	}

	if converted.Duration != 3010*time.Millisecond {
		t.Errorf("the converted recording is %v long, want the 3.01 seconds the program stated last", converted.Duration)
	}
}

// A program that says no running time is a conversion that names no
// length, and the converter returns no length rather than guessing one.
func TestTheConverterReportsNoLengthWhenTheProgramStatedNone(t *testing.T) {
	converter := NewAt(aProgramThatConvertsWithProgress(t,
		"video:0kB audio:3kB subtitle:0kB other streams:0kB muxing overhead: 33.0%\n",
	))

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	converted, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err != nil {
		t.Fatalf("the converter refused a recording: %v", err)
	}

	if converted.Duration != 0 {
		t.Errorf("the converted recording is %v long, want no length from output naming none", converted.Duration)
	}
}

// The running time is read from the progress of a conversion that ran: a
// failed conversion's transcript must not become a length for audio the
// converter did not produce.
func TestAFailedConversionReportsNoLength(t *testing.T) {
	converter := NewAt(aProgramThatFailsWith(t,
		"size=       4kB time=00:00:03.01 bitrate=  10.8kbits/s speed=0.42x\\nError opening output files: Invalid argument\\n",
	))

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	converted, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err == nil {
		t.Fatal("a failing conversion program reported no failure")
	}

	if converted.Duration != 0 {
		t.Errorf("the kept recording is %v long, want no length: the converter produced nothing here", converted.Duration)
	}
}

// The status view reports whether this deployment converts audio at all.
func TestTheConverterReportsWhetherItsProgramRanItsProbe(t *testing.T) {
	if available := NewAt(aProgramIsGiven(t, filtersWithLoudnorm)).Available(); !available {
		t.Error("Available() = false for a program that answered the filter probe, want true: this deployment converts")
	}

	missing := NewAt(filepath.Join(t.TempDir(), "ffmpeg-9.0.2"))

	if available := missing.Available(); available {
		t.Error("Available() = true for a program that is not there, want false: no audio conversion will be performed")
	}
}

// TestTheConverterReportsAProgramThatWentAwayAfterStartup: the probe that decides
// whether this server has a converter runs once, at startup, against a program the
// server wrote into a disposable folder. The operating system may take that folder
// away while the server is running, and the server finds out by failing to run the
// program: what it reports has to carry why nothing converted.
func TestTheConverterReportsAProgramThatWentAwayAfterStartup(t *testing.T) {
	path := aProgramIsGiven(t, filtersWithLoudnorm)

	converter := NewAt(path)

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	if _, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil); err != nil {
		t.Fatalf("the program this converter was given refused its first recording: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("the test cannot take the program away: %v", err)
	}

	_, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil)
	if err == nil {
		t.Fatal("a converter whose program went away mid-run reported nothing")
	}

	if reason := strings.TrimPrefix(err.Error(), "ffmpeg:"); strings.TrimSpace(reason) == "" {
		t.Errorf("the failure report = %q, want the reason the program could not be run: it is the only thing that says why nothing converted", err.Error())
	}
}

// TestAConverterWhoseProgramWentAwayStopsClaimingItHasOne: the status view answers
// whether this deployment converts audio from the same startup probe. A program
// taken away mid-run leaves every conversion failing while the status view keeps
// saying the converter is there.
func TestAConverterWhoseProgramWentAwayStopsClaimingItHasOne(t *testing.T) {
	path := aProgramIsGiven(t, filtersWithLoudnorm)

	converter := NewAt(path)

	if !converter.Available() {
		t.Fatal("Available() = false before the program was taken away: this test's program answers the filter probe")
	}

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	if _, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil); err != nil {
		t.Fatalf("the program this converter was given refused its first recording: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("the test cannot take the program away: %v", err)
	}

	if _, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil); err == nil {
		t.Fatal("a converter whose program went away mid-run reported nothing")
	}

	if converter.Available() {
		t.Error("Available() = true after its program went away, want false: the status view describes the converter this server can run now")
	}
}

// aProgramThatHangsOnItsFirstConversion writes a program that answers the filter
// probe with the given filter list: its first conversion drains what it is handed,
// writes the marker, and then hangs until it is killed, and every conversion after
// the first converts. The marker is how the test knows the program has started,
// and what the program reads to tell its first conversion from its later ones.
func aProgramThatHangsOnItsFirstConversion(t *testing.T, marker string) string {
	t.Helper()

	dir := t.TempDir()

	path := filepath.Join(dir, "ffmpeg")
	filtersFile := filepath.Join(dir, "filters")

	if err := os.WriteFile(filtersFile, []byte(filtersWithLoudnorm), 0644); err != nil {
		t.Fatalf("the test cannot write the filter list it was given: %v", err)
	}

	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-filters\" ]; then\n" +
		"    cat \"" + filtersFile + "\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"cat > /dev/null\n" +
		"if [ -f \"" + marker + "\" ]; then\n" +
		"  printf 'converted by the program the server was given'\n" +
		"  exit 0\n" +
		"fi\n" +
		"printf 'started' > \"" + marker + "\"\n" +
		"exec sleep 30\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program it was given: %v", err)
	}

	return path
}

// TestACancelledConversionLeavesTheConverterClaimed is the client that went away
// mid-recording: the run belongs to a request whose context was cancelled, the
// program had started and said nothing before it was killed. The conversion reports
// its failure and keeps the recording — but the program is not gone, so the claim
// stands and the next conversion runs.
func TestACancelledConversionLeavesTheConverterClaimed(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")

	converter := NewAt(aProgramThatHangsOnItsFirstConversion(t, marker))

	in := ports.AudioFile{Filename: "call.wav", Mime: "audio/wav", Data: recordedRecording(t)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type outcome struct {
		converted ports.AudioFile
		err       error
	}

	done := make(chan outcome, 1)

	go func() {
		converted, err := converter.Convert(ctx, in, domain.AudioConversionEnabled, nil)
		done <- outcome{converted, err}
	}()

	// the cancel kills a running conversion, so it waits until the program has
	// started: the marker is the program's own saying so
	started := time.Now()

	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}

		if time.Since(started) > 10*time.Second {
			t.Fatal("the program the converter was given never started")
		}

		time.Sleep(10 * time.Millisecond)
	}

	cancel()

	select {
	case got := <-done:
		if got.err == nil {
			t.Fatal("a conversion its caller stopped reported no failure")
		}

		if !bytes.Equal(got.converted.Data, in.Data) {
			t.Error("the recording was changed by a conversion its caller stopped")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the conversion its caller stopped never came back")
	}

	if !converter.Available() {
		t.Error("Available() = false after a conversion its caller stopped, want true: the program started and the caller went away, and the converter is not gone")
	}

	if _, err := converter.Convert(context.Background(), in, domain.AudioConversionEnabled, nil); err != nil {
		t.Errorf("the conversion after the stopped one = %v, want it to run", err)
	}
}
