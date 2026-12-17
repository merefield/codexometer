//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestUpdateCleanupWaitsForOtherDashboards(t *testing.T) {
	if os.Getenv("CODEXOMETER_TEST_HOLD_OPEN") != "" {
		fmt.Fprintln(os.Stdout, "ready")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "update-fixture.exe")
	if err := os.WriteFile(target, data, 0755); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(dir, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "new.exe"), []byte("updated"), 0755); err != nil {
		t.Fatal(err)
	}

	dashboard := exec.CommandContext(t.Context(), target, "-test.run=^TestUpdateCleanupWaitsForOtherDashboards$")
	dashboard.Env = append(os.Environ(), "CODEXOMETER_TEST_HOLD_OPEN=1")
	input, err := dashboard.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := dashboard.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := dashboard.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = input.Close()
		if dashboard.ProcessState == nil {
			_ = dashboard.Wait()
		}
	})
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("dashboard did not start: %q, %v", line, err)
	}

	updater := exec.CommandContext(t.Context(), target, "-test.run=^TestUpdateReplacesRunningExecutable$")
	updater.Env = append(os.Environ(), "CODEXOMETER_TEST_SWAP_DIR="+dir)
	if out, err := updater.CombinedOutput(); err != nil {
		t.Fatalf("replace running binary: %v: %s", err, out)
	}
	backup := filepath.Join(stage, "previous.exe")
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("old executable was not retained while in use: %v", err)
	}

	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if err := dashboard.Wait(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		_, err := os.Stat(stage)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("old executable was not cleaned after the dashboard exited: %s", backup)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
