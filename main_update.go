package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/merefield/codexometer/internal/version"
	"golang.org/x/mod/semver"
)

const (
	updateModule = "github.com/merefield/codexometer"
	latestURL    = "https://api.github.com/repos/merefield/codexometer/releases/latest"
)

// Set only by GoReleaser. A tagged checkout can have the exact same display
// version as a release; never replace it based on the version string alone.
var releaseBuild string

func runUpdate(args []string, stdout, stderr io.Writer, deps dependencies) int {
	const usage = "Usage: codexometer update [--check]"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, usage)
		fmt.Fprintln(stdout, "Update this executable to the latest stable release. --check only reports versions.")
		return 0
	}
	if len(args) > 1 || (len(args) == 1 && args[0] != "--check") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	// Let an in-progress replacement finish or roll back on Ctrl+C.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := deps.update(ctx, len(args) == 1, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, "codexometer update:", err)
		return 1
	}
	return 0
}

func latestRelease(ctx context.Context, client *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "codexometer-update")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("check GitHub releases: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub release check returned HTTP %d; try again later", resp.StatusCode)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool
		Prerelease bool
	}
	data, err := io.ReadAll(http.MaxBytesReader(nil, resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read GitHub release: %w", err)
	}
	if json.Unmarshal(data, &release) != nil || release.Draft || release.Prerelease ||
		release.Tag == "" || semver.Canonical(release.Tag) != release.Tag || semver.Prerelease(release.Tag) != "" {
		return "", fmt.Errorf("GitHub did not return a valid stable release tag")
	}
	return release.Tag, nil
}

type installKind int

const (
	localBuild installKind = iota
	releaseInstall
	goInstall
)

func installation(tag, path string, build *debug.BuildInfo) installKind {
	if releaseBuild == "true" {
		return releaseInstall
	}
	if build != nil && build.Main.Path == updateModule && build.Main.Sum != "" &&
		build.Main.Replace == nil && build.Main.Version == tag && semver.Prerelease(tag) == "" &&
		!transientGoExecutable(path) {
		return goInstall
	}
	return localBuild
}

// A tagged go run has the same module metadata as go install, but its
// executable lives in Go's temporary or content-addressed build cache. Those
// files are ephemeral and must never be treated as the user's installation.
func transientGoExecutable(path string) bool {
	if cache := os.Getenv("GOCACHE"); cache != "" && cache != "off" && pathWithin(path, cache) {
		return true
	}
	if cache, err := os.UserCacheDir(); err == nil && pathWithin(path, filepath.Join(cache, "go-build")) {
		return true
	}
	if relative, err := filepath.Rel(os.TempDir(), path); err == nil && relative != "." && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		first, _, _ := strings.Cut(filepath.ToSlash(relative), "/")
		return strings.HasPrefix(first, "go-build")
	}
	return false
}

func pathWithin(path, directory string) bool {
	relative, err := filepath.Rel(directory, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func updateSelf(ctx context.Context, check bool, stdout, stderr io.Writer) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	target, err := os.Lstat(path)
	if err != nil {
		return err
	}
	tag, err := latestRelease(ctx, &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})
	if err != nil {
		return err
	}
	if err := verifyTarget(path, target); err != nil {
		return err
	}
	current := "v" + version.Current()
	build, _ := debug.ReadBuildInfo()
	return updateCopy(ctx, current, tag, path, installation(current, path, build), check, stdout, stderr)
}

func updateCopy(ctx context.Context, current, latest, path string, kind installKind, check bool, stdout, stderr io.Writer) error {
	if containsTerminalControl(path) {
		return fmt.Errorf("unsafe installation target %q", path)
	}
	fmt.Fprintf(stdout, "Codexometer %s  //  Latest stable %s\n", current, latest)
	if kind == localBuild || !semver.IsValid(current) {
		fmt.Fprintln(stdout, "Local or unrecognised build. Update your checkout and rebuild, or use the release installer.")
		if check {
			return nil
		}
		return fmt.Errorf("not replacing %q", path)
	}
	switch semver.Compare(current, latest) {
	case 0:
		fmt.Fprintln(stdout, "Already up to date.")
		return nil
	case 1:
		fmt.Fprintln(stdout, "This copy is newer than the latest stable release. Not downgrading.")
		return nil
	}
	fmt.Fprintf(stdout, "Release notes: https://%s/releases/tag/%s\n", updateModule, latest)
	if managedInstall(path) {
		fmt.Fprintf(stdout, "Use your package manager to update %s.\n", path)
		if check {
			return nil
		}
		return fmt.Errorf("not replacing a package-managed installation")
	}
	if check {
		fmt.Fprintf(stdout, "Update available for %s. Run codexometer update to install it.\n", path)
		return nil
	}
	target, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !target.Mode().IsRegular() {
		return fmt.Errorf("unsafe installation target %q", path)
	}
	fmt.Fprintf(stdout, "Updating %s to %s…\n", path, latest)
	if err := installUpdate(ctx, path, target, latest, kind, stdout, stderr); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Updated to %s. Restart any open Codexometer dashboards to use it.\n", latest)
	return nil
}

// Check the resolved path, not the symlink placed on PATH by package managers.
func managedInstall(path string) bool {
	path = strings.ToLower(filepath.ToSlash(path))
	for _, part := range []string{"/cellar/", "/caskroom/", "/nix/store/", "/snap/", "/scoop/apps/", "/chocolatey/", "/winget/packages/"} {
		if strings.Contains(path, part) {
			return true
		}
	}
	return strings.HasPrefix(path, "/usr/bin/") || strings.HasPrefix(path, "/bin/")
}
