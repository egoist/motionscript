package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultRepo is the GitHub repository hosting releases.
	DefaultRepo = "egoist/motionscript"
	// CheckInterval is the minimum duration between detached background checks.
	CheckInterval = 24 * time.Hour
	// InternalCheckCmd is the hidden subcommand spawned by detached background checks.
	InternalCheckCmd = "__check-update"
)

// State persists the last background update check result on disk.
type State struct {
	CheckedAt     time.Time `json:"checkedAt"`
	LatestVersion string    `json:"latestVersion"`
}

// Config controls updater behavior (overrideable in tests).
type Config struct {
	Repo       string
	BaseURL    string // default: "https://github.com"
	CachePath  string // default: os.UserCacheDir()/motionscript/update.json
	HTTPClient *http.Client
	GOOS       string
	GOARCH     string
}

func (c *Config) defaults() {
	if c.Repo == "" {
		c.Repo = DefaultRepo
	}
	if c.BaseURL == "" {
		c.BaseURL = "https://github.com"
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	if c.CachePath == "" {
		c.CachePath = defaultCachePath()
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	if c.GOOS == "" {
		c.GOOS = runtime.GOOS
	}
	if c.GOARCH == "" {
		c.GOARCH = runtime.GOARCH
	}
}

func defaultCachePath() string {
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "motionscript", "update.json")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".cache", "motionscript", "update.json")
	}
	return filepath.Join(os.TempDir(), "motionscript-update.json")
}

// Disabled reports whether automatic update checks are disabled by environment.
func Disabled() bool {
	if envTruthy(os.Getenv("MOS_NO_UPDATE_CHECK")) {
		return true
	}
	if envTruthy(os.Getenv("CI")) || envTruthy(os.Getenv("GITHUB_ACTIONS")) {
		return true
	}
	return false
}

func envTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// ReadState reads the cached update state. Returns zero State if missing or unreadable.
func ReadState(cachePath string) State {
	if cachePath == "" {
		cachePath = defaultCachePath()
	}
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return State{}
	}
	var st State
	_ = json.Unmarshal(data, &st)
	return st
}

// WriteState atomically writes the update state JSON file.
func WriteState(cachePath string, st State) error {
	if cachePath == "" {
		cachePath = defaultCachePath()
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := cachePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, cachePath)
}

// PendingNotice returns a formatted 1-line update notice if a newer version
// was already discovered by a previous background check, or "" otherwise.
func PendingNotice(currentVersion string, colorize bool) string {
	if Disabled() {
		return ""
	}
	st := ReadState("")
	if !IsNewer(st.LatestVersion, currentVersion) {
		return ""
	}
	cur := strings.TrimPrefix(currentVersion, "v")
	lat := strings.TrimPrefix(st.LatestVersion, "v")
	if colorize {
		return fmt.Sprintf("\033[33mUpdate available:\033[0m %s → \033[1;32m%s\033[0m  \033[2m(run \"mos upgrade\")\033[0m", cur, lat)
	}
	return fmt.Sprintf("Update available: %s -> %s (run \"mos upgrade\")", cur, lat)
}

// MaybeSpawnDailyCheck triggers a detached background check process if the last
// check is missing or older than CheckInterval (24h). It never blocks the caller.
func MaybeSpawnDailyCheck() {
	if Disabled() {
		return
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return
	}
	// Clean up any leftover Windows .old binary from a prior upgrade.
	cleanupOldBinary(exe)

	// Skip spawning when running ephemeral `go run` binaries in temp dirs.
	if isGoRunBinary(exe) {
		return
	}

	cachePath := defaultCachePath()
	st := ReadState(cachePath)
	if !st.CheckedAt.IsZero() && time.Since(st.CheckedAt) < CheckInterval {
		return
	}

	// Stamp checkedAt immediately so concurrent mos invocations don't stampede.
	st.CheckedAt = time.Now().UTC()
	_ = WriteState(cachePath, st)

	cmd := exec.Command(exe, InternalCheckCmd)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	detachCmd(cmd)
	if err := cmd.Start(); err == nil && cmd.Process != nil {
		_ = cmd.Process.Release()
	}
}

func isGoRunBinary(exe string) bool {
	cleaned := filepath.Clean(exe)
	if strings.Contains(cleaned, "go-build") {
		return true
	}
	tmp := filepath.Clean(os.TempDir())
	return tmp != "" && strings.HasPrefix(cleaned, tmp+string(filepath.Separator))
}

// RunBackgroundCheck performs the network version check and updates the cache file.
// Called by the detached `mos __check-update` subprocess.
func RunBackgroundCheck(ctx context.Context, cfg Config) error {
	cfg.defaults()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	latest, err := LatestVersion(ctx, cfg)
	if err != nil {
		return err
	}
	return WriteState(cfg.CachePath, State{
		CheckedAt:     time.Now().UTC(),
		LatestVersion: strings.TrimPrefix(latest, "v"),
	})
}

// LatestVersion discovers the latest release tag without hitting the rate-limited
// GitHub REST API by inspecting the redirect target of /releases/latest.
func LatestVersion(ctx context.Context, cfg Config) (string, error) {
	cfg.defaults()
	latestURL := fmt.Sprintf("%s/%s/releases/latest", cfg.BaseURL, cfg.Repo)

	client := *cfg.HTTPClient
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "motionscript-updater")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("check latest release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := resp.Header.Get("Location")
		if idx := strings.LastIndex(loc, "/tag/"); idx >= 0 {
			tag := strings.TrimSpace(loc[idx+len("/tag/"):])
			if tag != "" {
				return tag, nil
			}
		}
		return "", fmt.Errorf("unexpected release redirect location %q", loc)
	}
	return "", fmt.Errorf("failed to resolve latest release (HTTP %d)", resp.StatusCode)
}

// UpgradeOptions controls manual `mos upgrade`.
type UpgradeOptions struct {
	CurrentVersion string
	TargetVersion  string // empty = latest
	Force          bool
	CheckOnly      bool
	ExePath        string // empty = os.Executable()
	Config         Config
	Out            io.Writer
}

// UpgradeResult describes the outcome of Upgrade.
type UpgradeResult struct {
	CurrentVersion string
	TargetVersion  string
	Updated        bool
	ExePath        string
}

// Upgrade checks for (and optionally installs) a new release of mos.
func Upgrade(ctx context.Context, opts UpgradeOptions) (UpgradeResult, error) {
	cfg := opts.Config
	cfg.defaults()
	out := opts.Out
	if out == nil {
		out = io.Discard
	}

	tag := strings.TrimSpace(opts.TargetVersion)
	if tag == "" {
		var err error
		tag, err = LatestVersion(ctx, cfg)
		if err != nil {
			return UpgradeResult{}, err
		}
	} else if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}

	targetVer := strings.TrimPrefix(tag, "v")
	curVer := strings.TrimPrefix(opts.CurrentVersion, "v")

	res := UpgradeResult{
		CurrentVersion: curVer,
		TargetVersion:  targetVer,
	}

	// Keep the local cache fresh whenever the user checks or upgrades manually.
	if opts.TargetVersion == "" {
		_ = WriteState(cfg.CachePath, State{
			CheckedAt:     time.Now().UTC(),
			LatestVersion: targetVer,
		})
	}

	if opts.CheckOnly {
		return res, nil
	}

	if !opts.Force && opts.TargetVersion == "" && !IsNewer(targetVer, curVer) {
		return res, nil
	}
	if !opts.Force && opts.TargetVersion != "" && CompareSemver(targetVer, curVer) == 0 {
		return res, nil
	}

	exePath := opts.ExePath
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return res, fmt.Errorf("locate current executable: %w", err)
		}
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	res.ExePath = exePath

	archiveName, binName := releaseAssetNames(cfg.GOOS, cfg.GOARCH)
	baseDownload := fmt.Sprintf("%s/%s/releases/download/%s", cfg.BaseURL, cfg.Repo, tag)

	fmt.Fprintf(out, "Downloading mos %s (%s/%s)...\n", tag, cfg.GOOS, cfg.GOARCH)
	archiveBytes, err := fetchBytes(ctx, cfg.HTTPClient, baseDownload+"/"+archiveName)
	if err != nil {
		return res, fmt.Errorf("download %s: %w", archiveName, err)
	}

	// Verify SHA-256 against checksums.txt
	checksumsBytes, err := fetchBytes(ctx, cfg.HTTPClient, baseDownload+"/checksums.txt")
	if err != nil {
		return res, fmt.Errorf("download checksums.txt: %w", err)
	}
	if err := verifyChecksum(archiveName, archiveBytes, checksumsBytes); err != nil {
		return res, err
	}

	// Extract binary bytes
	var binBytes []byte
	if strings.HasSuffix(archiveName, ".zip") {
		binBytes, err = extractFromZip(archiveBytes, binName)
	} else {
		binBytes, err = extractFromTarGz(archiveBytes, binName)
	}
	if err != nil {
		return res, fmt.Errorf("extract %s: %w", binName, err)
	}

	// Stage temporary binary in the same directory as exePath for atomic rename.
	dir := filepath.Dir(exePath)
	tmpFile, err := os.CreateTemp(dir, ".mos-upgrade-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return res, fmt.Errorf("permission denied writing to %s (try running with sudo: sudo mos upgrade)", dir)
		}
		return res, fmt.Errorf("stage upgrade binary: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(binBytes); err != nil {
		tmpFile.Close()
		return res, err
	}
	if err := tmpFile.Close(); err != nil {
		return res, err
	}

	if err := replaceBinary(exePath, tmpPath); err != nil {
		return res, err
	}
	cleanupTmp = false
	res.Updated = true
	return res, nil
}

func releaseAssetNames(goos, goarch string) (archiveName, binName string) {
	if goos == "windows" {
		return fmt.Sprintf("mos_%s_%s.zip", goos, goarch), "mos.exe"
	}
	return fmt.Sprintf("mos_%s_%s.tar.gz", goos, goarch), "mos"
}

func fetchBytes(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "motionscript-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	return io.ReadAll(resp.Body)
}

func verifyChecksum(filename string, data, checksums []byte) error {
	expected := ""
	sc := bufio.NewScanner(bytes.NewReader(checksums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[1] == filename {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	if expected == "" {
		return fmt.Errorf("checksum entry for %s not found in checksums.txt", filename)
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return fmt.Errorf("checksum mismatch for %s (expected %s, got %s)", filename, expected, actual)
	}
	return nil
}

func extractFromTarGz(archive []byte, wantName string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(hdr.Name) == wantName && hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
	return nil, fmt.Errorf("%s not found in tar.gz archive", wantName)
}

func extractFromZip(archive []byte, wantName string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if filepath.Base(f.Name) == wantName {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("%s not found in zip archive", wantName)
}
