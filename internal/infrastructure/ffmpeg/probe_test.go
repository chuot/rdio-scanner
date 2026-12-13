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
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rdio-scanner/internal/application/ports"
)

// The status view reports whether this deployment measures the length of a
// recording at all.
func TestTheProberReportsWhetherItsProgramRanItsProbe(t *testing.T) {
	if available := NewProberAt(aProberProgramIsGiven(t), t.TempDir()).Available(); !available {
		t.Error("Available() = false for a program that answered the version probe, want true: this deployment measures lengths")
	}

	missing := NewProberAt(filepath.Join(t.TempDir(), "ffprobe-9.0.2"), t.TempDir())

	if available := missing.Available(); available {
		t.Error("Available() = true for a program that is not there, want false: no audio length will be measured")
	}
}

// TestTheProberDropsItsClaimWhenTheProgramCannotBeRun: a deployment can lose ffprobe
// after startup — an upgrade, a cleanup, a container rebuilt without it. The next probe
// observes the program cannot be run, and the claim drops, so the status view stops
// claiming a prober that is not there — the way the converter drops its claim.
func TestTheProberDropsItsClaimWhenTheProgramCannotBeRun(t *testing.T) {
	program := aProberProgramIsGiven(t)
	prober := NewProberAt(program, t.TempDir())

	if !prober.Available() {
		t.Fatal("Available() = false for a program that answered the version probe, want true")
	}

	if err := os.Remove(program); err != nil {
		t.Fatalf("the test cannot remove the program it was given: %v", err)
	}

	if _, err := prober.Probe(context.Background(), ports.AudioFile{
		Filename: "call.wav",
		Mime:     "audio/wav",
		Data:     []byte("this is not a recording, it is a sentence about a recording"),
	}); err == nil {
		t.Fatal("a probe of a program that is gone reported no failure")
	}

	if prober.Available() {
		t.Error("Available() = true after a probe found the program cannot be run, want false: the status view must not claim a prober that is gone")
	}
}

// TestTheProberKeepsItsClaimWhenTheProgramRefusedTheRecording: a program that ran and
// refused the recording is not a program that is gone — the refusal is about the
// recording, not the deployment. The claim stands, the way the converter's does, and
// the next recording gets its measurement.
func TestTheProberKeepsItsClaimWhenTheProgramRefusedTheRecording(t *testing.T) {
	prober := NewProberAt(aProberProgramThatRefusesTheRecording(t), t.TempDir())

	if _, err := prober.Probe(context.Background(), ports.AudioFile{
		Filename: "call.wav",
		Mime:     "audio/wav",
		Data:     []byte("this is not a recording, it is a sentence about a recording"),
	}); err == nil {
		t.Fatal("a probe program that refused the recording reported no failure")
	}

	if !prober.Available() {
		t.Error("Available() = false after the program ran and refused the recording, want true: a program that ran is not a program that is gone")
	}
}

// TestTheProberReportsWhyTheProgramRefusedTheRecording: the reason a recording was
// refused is what an administrator reads in order to fix the recording that could
// not be measured. The probe program states its reason on its standard error, and
// the prober runs it with -v error, so the reason is all the program says; the
// report carries it instead of only the exit the run gave. The report is spent the
// way the converter's is: the tail of what the program said, 512 bytes, one quiet
// line.
func TestTheProberReportsWhyTheProgramRefusedTheRecording(t *testing.T) {
	prober := NewProberAt(aProberProgramThatRefusesTheRecording(t), t.TempDir())

	_, err := prober.Probe(context.Background(), ports.AudioFile{
		Filename: "call.wav",
		Mime:     "audio/wav",
		Data:     []byte("this is not a recording, it is a sentence about a recording"),
	})
	if err == nil {
		t.Fatal("a probe program that refused the recording reported no failure")
	}

	message := err.Error()

	if !strings.Contains(message, "Invalid data found when processing input") {
		t.Errorf("the probe report = %q, want the refusal the program gave for refusing the recording", message)
	}

	if strings.Contains(message, "the first thing the program said") {
		t.Errorf("the probe report = %q, want the head of what the program said left out: the budget is spent on the tail", message)
	}

	if strings.ContainsAny(message, "\n\r\t\x1b") {
		t.Errorf("the probe report = %q, want no newlines, tabs, or escapes: it is one log line", message)
	}

	if len(message) > len("ffprobe: ")+512 {
		t.Errorf("the probe report = %d bytes, want at most 512 after the prefix: %q",
			len(message), message[:min(len(message), 80)])
	}
}

// aProberProgramIsGiven writes a program that answers the version probe and reports its path. The test
// is about whether the probe ran, and not about what the host's ffprobe happens to say.
func aProberProgramIsGiven(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "ffprobe")

	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-version\" ]; then\n" +
		"    echo \"ffprobe version 9.0.2\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"exit 0\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program it was given: %v", err)
	}

	return path
}

// aProberProgramThatRefusesTheRecording writes a program that answers the version
// probe and then refuses every recording it is handed the way ffprobe does: a
// transcript on its standard error and a failure exit. The transcript is longer
// than the report's budget and carries the refusal at its end, the way a real
// program states its reason after whatever came before; it travels through a file,
// so nothing about its shape is flattened on the way to the prober.
func aProberProgramThatRefusesTheRecording(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	path := filepath.Join(dir, "ffprobe")
	transcriptFile := filepath.Join(dir, "transcript")

	transcript := "the first thing the program said\n" +
		strings.Repeat("middle ", 100) +
		"Invalid data found when processing input\n"

	if err := os.WriteFile(transcriptFile, []byte(transcript), 0644); err != nil {
		t.Fatalf("the test cannot write the transcript it was given: %v", err)
	}

	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-version\" ]; then\n" +
		"    echo \"ffprobe version 9.0.2\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"cat \"" + transcriptFile + "\" >&2\n" +
		"exit 1\n"

	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatalf("the test cannot write the program it was given: %v", err)
	}

	return path
}
