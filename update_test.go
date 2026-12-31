package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.4.0", "v0.3.9", true}, {"v0.10.0", "v0.9.0", true}, {"v1.0.0", "v0.99.99", true},
		{"v0.3.0", "v0.3.0", false}, {"v0.2.9", "v0.3.0", false},
		{"latest", "v0.3.0", false}, {"v1.0", "v0.3.0", false}, {"v1.0.-1", "v0.3.0", false},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func makeZip(t *testing.T, name, content string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	h.SetMode(0755)
	f, e := w.CreateHeader(h)
	if e == nil {
		_, e = f.Write([]byte(content))
	}
	if e == nil {
		e = w.Close()
	}
	if e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func TestUnzipRefusesUnsafePath(t *testing.T) {
	for _, name := range []string{"../evil", `..\evil`, "/evil", "a/../../evil"} {
		if e := unzip(makeZip(t, name, "x"), t.TempDir()); e == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}

func TestInstallUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the program")
	}
	const version = "v99.0.0"
	base := fmt.Sprintf("mikeTOTP-%s-%s-%s", version, runtime.GOOS, runtime.GOARCH)
	for _, c := range []struct {
		name, reports string
		badSum, fails bool
	}{
		{name: "good", reports: version},
		{name: "checksum", reports: version, badSum: true, fails: true},
		{name: "wrong version", reports: "v1.0.0", fails: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			script := "#!/bin/sh\necho mikeTOTP " + c.reports + "\n"
			archive := makeZip(t, base+"/mikeTOTP", script)
			sum := sha256.Sum256(archive)
			if c.badSum {
				sum[0]++
			}
			mux := http.NewServeMux()
			mux.Handle("/latest", http.RedirectHandler("/tag/"+version, http.StatusFound))
			mux.HandleFunc("/tag/"+version, func(http.ResponseWriter, *http.Request) {})
			mux.HandleFunc("/download/"+version+"/SHA256SUMS.txt", func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, "%x  %s.zip\n", sum, base)
			})
			mux.HandleFunc("/download/"+version+"/"+base+".zip", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) })
			server := httptest.NewServer(mux)
			defer server.Close()
			defer func(old string) { updateBase = old }(updateBase)
			updateBase = server.URL

			if v, e := latestVersion(context.Background()); e != nil || v != version {
				t.Fatalf("latest: %q, %v", v, e)
			}
			dir := t.TempDir()
			exe := filepath.Join(dir, "my-totp")
			if e := os.WriteFile(exe, []byte("old"), 0755); e != nil {
				t.Fatal(e)
			}
			i, e := findInstallation(exe)
			if e != nil {
				t.Fatal(e)
			}
			e = installUpdate(context.Background(), Store{t.TempDir()}, i, version)
			if (e != nil) != c.fails {
				t.Fatalf("install: %v", e)
			}
			want := script
			if c.fails {
				want = "old"
			}
			if got, _ := os.ReadFile(exe); string(got) != want {
				t.Errorf("program is now %q", got)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("files left behind: %v", entries)
			}
		})
	}
}

func TestSwapRestoresOldFiles(t *testing.T) {
	dir, staging, fresh := t.TempDir(), t.TempDir(), t.TempDir()
	for _, f := range []string{filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(fresh, "a")} {
		if e := os.WriteFile(f, []byte(f), 0644); e != nil {
			t.Fatal(e)
		}
	}
	// The new b is missing, so a must be restored.
	if e := (installation{dir: dir, targets: []string{"a", "b"}}).swap(fresh, staging); e == nil {
		t.Fatal("no error")
	}
	for _, n := range []string{"a", "b"} {
		if got, _ := os.ReadFile(filepath.Join(dir, n)); !strings.HasPrefix(string(got), dir) {
			t.Errorf("%s not restored: %q", n, got)
		}
	}
}

func TestRetry(t *testing.T) {
	waits := []time.Duration{0, 0, 0}
	for _, c := range []struct{ failures, calls int }{{0, 1}, {2, 3}, {5, 3}} {
		calls := 0
		e := retry(context.Background(), waits, func() error {
			calls++
			if calls <= c.failures {
				return errors.New("offline")
			}
			return nil
		})
		if calls != c.calls || (e != nil) != (c.failures >= len(waits)) {
			t.Errorf("%d failures: %d calls, %v", c.failures, calls, e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := retry(ctx, []time.Duration{time.Hour}, func() error { t.Error("called"); return nil }); e == nil {
		t.Error("cancellation ignored")
	}
}

func TestLockTrayWaits(t *testing.T) {
	s := Store{t.TempDir()}
	unlock, e := s.lock("tray")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.lockTray(context.Background(), 0); e == nil {
		t.Fatal("second tray allowed")
	}
	time.AfterFunc(200*time.Millisecond, unlock)
	second, e := s.lockTray(context.Background(), 10*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	second()
}
