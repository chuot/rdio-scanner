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
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"time"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
)

// Prober measures how long recordings last by running ffprobe. It is the
// fallback for the calls the converter could not measure, and it writes the
// audio to a temporary file because ffprobe cannot seek a stream; whether
// ffprobe is installed is decided once at startup.
type Prober struct {
	// program is the ffprobe this prober runs: the one the server carries inside
	// its own binary, or the host's.
	program string

	// workDir is the folder the probe files are written into — the same folder the server
	// writes its programs into — created on first use and emptied by every probe.
	workDir string

	// available is whether this prober can run its probe: the startup version probe
	// decides the claim, and a probe that observes the program cannot be run clears it.
	available bool

	// warned records that the missing prober has already been reported: one line per server
	// run, and silence after it, which is what a deployment without ffprobe sees.
	warned bool

	// mutex guards warned and the probe result against the concurrent handlers that read
	// them, the same guard the converter holds.
	mutex sync.Mutex
}

// NewProber builds the prober for the ffprobe this deployment installs, which is the one
// found on the PATH, working in the folder the server was given.
func NewProber(workDir string) *Prober {
	return NewProberAt("ffprobe", workDir)
}

// NewProberAt builds the prober for the ffprobe at the path the server was given, which is
// the one it carries inside its own binary and writes out to its folder before running it.
func NewProberAt(program string, workDir string) *Prober {
	prober := &Prober{program: program, workDir: workDir}

	command := exec.Command(program, "-hide_banner", "-version")

	if err := command.Run(); err == nil {
		prober.available = true
	}

	return prober
}

// probedRecordingFormat is the part of the ffprobe answer this prober asked
// for, read with the same recipe the build's ffmpeg check uses.
type probedRecordingFormat struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

// Probe reports how long one recording lasts, through a temporary file
// removed on every way this ends. A recording ffprobe cannot read and a
// deployment without ffprobe each report an error and name no length.
func (prober *Prober) Probe(ctx context.Context, in ports.AudioFile) (time.Duration, error) {
	if missing, err := prober.notInstalled(); missing {
		return 0, err
	}

	if err := os.MkdirAll(prober.workDir, 0755); err != nil {
		return 0, fmt.Errorf("the server cannot prepare %s for a probe: %w", prober.workDir, err)
	}

	temporary, err := os.CreateTemp(prober.workDir, "probe-*"+path.Ext(in.Filename))
	if err != nil {
		return 0, fmt.Errorf("the server cannot prepare a probe file in %s: %w", prober.workDir, err)
	}

	defer os.Remove(temporary.Name())

	if _, err := temporary.Write(in.Data); err != nil {
		temporary.Close()

		return 0, fmt.Errorf("the server cannot write the recording it is probing: %w", err)
	}

	if err := temporary.Close(); err != nil {
		return 0, fmt.Errorf("the server cannot finish writing the recording it is probing: %w", err)
	}

	command := exec.CommandContext(ctx, prober.program,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "json",
		temporary.Name(),
	)

	out, err := command.Output()
	if err != nil {
		// The reason the probe program wrote is the reason to report: the prober
		// runs it with -v error, so its standard error carries exactly the refusal
		// and nothing else. The report is spent the way the converter's is — the
		// tail of what the program said, 512 bytes, sanitized to one quiet line —
		// and a program that could not be run at all writes nothing, so the error
		// the run itself gave stands in for what it would have said.
		report := ""

		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			report = string(exitErr.Stderr)
		}

		if strings.TrimSpace(report) == "" {
			report = err.Error()

			// A program that could not be run is gone: the claim drops, and the
			// status view stops claiming a prober that is not there. A run a
			// cancelled context killed is not a program that is gone — the program
			// started and the caller went away — so the claim stands and the next
			// probe runs.
			if command.Process == nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				prober.mutex.Lock()
				prober.available = false
				prober.mutex.Unlock()
			}
		}

		if len(report) > 512 {
			report = report[len(report)-512:]
		}

		return 0, fmt.Errorf("ffprobe: %s", strings.TrimSpace(domain.SanitizeText(report, 0)))
	}

	var probed probedRecordingFormat
	if err := json.Unmarshal(out, &probed); err != nil {
		return 0, fmt.Errorf("ffprobe: it said something unreadable about the recording: %w", err)
	}

	if probed.Format.Duration == "" {
		return 0, errors.New("ffprobe: the recording names no duration")
	}

	var seconds float64
	if _, err := fmt.Sscanf(probed.Format.Duration, "%g", &seconds); err != nil {
		return 0, fmt.Errorf("ffprobe: the duration %q is not a count of seconds", probed.Format.Duration)
	}

	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0, fmt.Errorf("ffprobe: the duration %q is not a length", probed.Format.Duration)
	}

	// ffprobe counts seconds to the microsecond; the server keeps the same count in the
	// duration it carries.
	return time.Duration(math.Round(seconds*1_000_000)) * time.Microsecond, nil
}

// Available reports whether the program this prober was given ran its probe,
// which is what the status view shows.
func (prober *Prober) Available() bool {
	prober.mutex.Lock()
	defer prober.mutex.Unlock()

	return prober.available
}

// notInstalled reports whether this deployment has no prober, and the reason to say so —
// which is said once per server run and left unsaid afterwards.
func (prober *Prober) notInstalled() (bool, error) {
	prober.mutex.Lock()
	defer prober.mutex.Unlock()

	if prober.available {
		return false, nil
	}

	if prober.warned {
		return true, nil
	}

	prober.warned = true

	return true, errors.New("ffprobe is not available, no audio length will be measured")
}
