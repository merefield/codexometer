package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// Use the same reviewed installers as a fresh install. Never fetch shell code
// at update time, and pass paths and the pinned tag as data, not source.

//go:embed install-release.sh
var unixInstaller string

//go:embed install-release.ps1
var windowsInstaller []byte

func updateEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		return strings.HasPrefix(name, "CODEXOMETER_") || strings.HasPrefix(name, "OPENAI_") ||
			name == "CODEX_API_KEY" || name == "DIGBENCH_API_TOKEN" || name == "GH_TOKEN" || name == "GITHUB_TOKEN"
	})
}

func installUpdate(ctx context.Context, path string, target os.FileInfo, tag string, kind installKind, stdout, stderr io.Writer) error {
	dir := filepath.Dir(path)
	if kind == releaseInstall && runtime.GOOS != "windows" {
		// The Unix installer already stages beside the destination and handles
		// sudo for protected directories such as /usr/local/bin.
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		digest := sha256.New()
		if _, err := io.Copy(digest, file); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "/bin/sh", "-s", "--", "--version", tag, "--bin-dir", dir)
		cmd.Stdin = strings.NewReader(unixInstaller)
		cmd.Env = append(updateEnvironment(), "CODEXOMETER_BIN_NAME="+filepath.Base(path), fmt.Sprintf("CODEXOMETER_UPDATE_SHA256=%x", digest.Sum(nil)))
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("release installer failed: %w", err)
		}
		return nil
	}

	// Go installs and Windows need a verified candidate before we replace
	// the running executable. Stage on the same filesystem as the target.
	stage, err := os.MkdirTemp(dir, ".codexometer-update-*")
	if err != nil {
		return fmt.Errorf("cannot stage update next to %q; check directory permissions: %w", path, err)
	}
	defer os.Remove(stage)
	binary := "codexometer"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	candidate := filepath.Join(stage, binary)
	defer os.Remove(candidate)
	if kind == goInstall {
		fmt.Fprintln(stdout, "Building with go install…")
		cmd := exec.CommandContext(ctx, "go", "install", updateModule+"@"+tag)
		cmd.Dir = stage
		cmd.Env = append(updateEnvironment(), "GOBIN="+stage, "GOWORK=off")
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go install %s@%s failed; check your Go toolchain: %w", updateModule, tag, err)
		}
		probe := exec.CommandContext(ctx, candidate, "--version")
		probe.Env = updateEnvironment()
		if out, err := probe.Output(); err != nil || strings.TrimSpace(string(out)) != "codexometer "+tag[1:] {
			return fmt.Errorf("the new Go build did not report the expected version %s", tag)
		}
	} else {
		script := filepath.Join(stage, "install-release.ps1")
		defer os.Remove(script)
		if err := os.WriteFile(script, windowsInstaller, 0600); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
			"-File", script, "-Version", tag, "-BinDir", stage)
		cmd.Env = updateEnvironment()
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("PowerShell release installer failed: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := verifyTarget(path, target); err != nil {
		return err
	}
	return replaceExecutable(path, candidate, stderr)
}

func verifyTarget(path string, target os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(current, target) || current.Size() != target.Size() || !current.ModTime().Equal(target.ModTime()) {
		return fmt.Errorf("installation changed while updating; check %q before retrying", path)
	}
	return nil
}

func replaceExecutable(path, candidate string, stderr io.Writer) error {
	if runtime.GOOS != "windows" {
		return os.Rename(candidate, path)
	}
	// A running Windows image can be renamed even when it cannot be
	// overwritten. The private stage doubles as a rollback directory.
	backup := filepath.Join(filepath.Dir(candidate), "previous.exe")
	if err := os.Rename(path, backup); err != nil {
		return fmt.Errorf("cannot move the running executable; close other dashboards and retry: %w", err)
	}
	if err := os.Rename(candidate, path); err != nil {
		if restore := os.Rename(backup, path); restore != nil {
			return fmt.Errorf("install failed (%w); restore %q to %q: %v", err, backup, path, restore)
		}
		return err
	}
	if err := os.Remove(backup); err != nil {
		// Windows may keep the old image locked until this process exits.
		// Another dashboard may also be using it, so retry for a bounded period.
		// Delete only that one file and its now-empty private directory.
		cleanup := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
			Wait-Process -Id $env:UpdaterPID -Timeout 30 -ErrorAction SilentlyContinue
			$deadline = [DateTime]::UtcNow.AddHours(1)
			do {
				try {
					[IO.File]::Delete($env:UpdaterBackup)
					[IO.Directory]::Delete([IO.Path]::GetDirectoryName($env:UpdaterBackup))
					exit 0
				} catch {
					if ([DateTime]::UtcNow -ge $deadline) { exit 1 }
					Start-Sleep -Milliseconds 250
				}
			} while ($true)`)
		cleanup.Env = append(updateEnvironment(), "UpdaterPID="+strconv.Itoa(os.Getpid()), "UpdaterBackup="+backup)
		if err := cleanup.Start(); err != nil {
			fmt.Fprintf(stderr, "After this command exits you can remove %q.\n", backup)
		} else {
			_ = cleanup.Process.Release()
		}
	}
	return nil
}
