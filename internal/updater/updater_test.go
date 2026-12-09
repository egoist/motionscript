package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"v0.1.0", "0.1.0", 0},
		{"0.2.0", "0.1.9", 1},
		{"0.1.0", "0.2.0", -1},
		{"1.0.0", "1.0.0-beta.1", 1},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.10.0", "1.2.0", 1},
	}
	for _, tc := range tests {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if !IsNewer("0.2.0", "0.1.0") {
		t.Fatal("expected 0.2.0 > 0.1.0")
	}
	if IsNewer("0.1.0", "0.1.0") {
		t.Fatal("expected 0.1.0 not newer than 0.1.0")
	}
}

func makeTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name:     name,
		Mode:     0o755,
		Size:     int64(len(content)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeZip(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fw, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUpgradeEndToEndWithChecksumVerification(t *testing.T) {
	newBin := []byte("#!/bin/sh\necho mos 0.2.0\n")
	tarArchive := makeTarGz(t, "mos", newBin)
	zipArchive := makeZip(t, "mos.exe", newBin)

	tarSum := sha256.Sum256(tarArchive)
	zipSum := sha256.Sum256(zipArchive)
	checksums := fmt.Sprintf("%s  mos_linux_amd64.tar.gz\n%s  mos_windows_amd64.zip\n",
		hex.EncodeToString(tarSum[:]), hex.EncodeToString(zipSum[:]))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/egoist/motionscript/releases/latest":
			http.Redirect(w, r, "/egoist/motionscript/releases/tag/v0.2.0", http.StatusFound)
		case "/egoist/motionscript/releases/download/v0.2.0/mos_linux_amd64.tar.gz":
			w.Write(tarArchive)
		case "/egoist/motionscript/releases/download/v0.2.0/mos_windows_amd64.zip":
			w.Write(zipArchive)
		case "/egoist/motionscript/releases/download/v0.2.0/checksums.txt":
			w.Write([]byte(checksums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	exePath := filepath.Join(dir, "mos")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	cachePath := filepath.Join(dir, "update.json")

	// Test background check populates cache
	cfg := Config{
		BaseURL:    srv.URL,
		CachePath:  cachePath,
		HTTPClient: srv.Client(),
		GOOS:       "linux",
		GOARCH:     "amd64",
	}
	if err := RunBackgroundCheck(context.Background(), cfg); err != nil {
		t.Fatalf("RunBackgroundCheck failed: %v", err)
	}
	st := ReadState(cachePath)
	if st.LatestVersion != "0.2.0" {
		t.Fatalf("expected cached latest 0.2.0, got %+v", st)
	}

	// Test full upgrade replaces binary atomically
	res, err := Upgrade(context.Background(), UpgradeOptions{
		CurrentVersion: "0.1.0",
		ExePath:        exePath,
		Config:         cfg,
	})
	if err != nil {
		t.Fatalf("Upgrade failed: %v", err)
	}
	if !res.Updated || res.TargetVersion != "0.2.0" {
		t.Fatalf("unexpected UpgradeResult: %+v", res)
	}
	got, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, newBin) {
		t.Fatalf("binary contents not updated: got %q", string(got))
	}

	// Also verify zip extraction path
	winExe := filepath.Join(dir, "mos.exe")
	if err := os.WriteFile(winExe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	winCfg := cfg
	winCfg.GOOS = "windows"
	resWin, err := Upgrade(context.Background(), UpgradeOptions{
		CurrentVersion: "0.1.0",
		ExePath:        winExe,
		Config:         winCfg,
	})
	if err != nil {
		t.Fatalf("Windows zip Upgrade failed: %v", err)
	}
	if !resWin.Updated {
		t.Fatalf("expected windows upgrade to apply")
	}

	// Verify already up-to-date is a no-op
	resNoop, err := Upgrade(context.Background(), UpgradeOptions{
		CurrentVersion: "0.2.0",
		ExePath:        exePath,
		Config:         cfg,
	})
	if err != nil {
		t.Fatalf("no-op upgrade failed: %v", err)
	}
	if resNoop.Updated {
		t.Fatal("expected no-op when already on 0.2.0")
	}
}
