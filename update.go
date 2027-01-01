package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// updateBase is the releases page. It is contacted only when the user asks, or at
// start if they turned that on.
var updateBase = projectURL + "/releases"

const (
	maxDownload   = 100 << 20
	stagingPrefix = ".mikeTOTP-update-"
)

func currentVersion() string { return "v" + strings.TrimSpace(versionFile) }

func parseVersion(v string) (out [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if !strings.HasPrefix(v, "v") || len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, e := strconv.ParseUint(p, 10, 31)
		if e != nil {
			return out, false
		}
		out[i] = int(n)
	}
	return out, true
}

func newerVersion(candidate, current string) bool {
	a, okA := parseVersion(candidate)
	b, okB := parseVersion(current)
	if !okA || !okB {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func fetch(ctx context.Context, url string, limit int64) ([]byte, *http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if e != nil {
		return nil, nil, e
	}
	res, e := http.DefaultClient.Do(req)
	if e != nil {
		return nil, nil, errors.New("could not reach GitHub")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, nil, userErrorf("GitHub answered %s", res.Status)
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil {
		return nil, nil, errors.New("download interrupted")
	}
	if int64(len(data)) > limit {
		return nil, nil, errors.New("download is too large")
	}
	return data, res, nil
}

// latestVersion follows the "latest" link, which leads to the release's tag.
func latestVersion(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, res, e := fetch(ctx, updateBase+"/latest", 10<<20)
	if e != nil {
		return "", e
	}
	v := path.Base(res.Request.URL.Path)
	if _, ok := parseVersion(v); !ok {
		return "", errors.New("no release found")
	}
	return v, nil
}

// startCheckWaits are the pauses before each try of the check at start: right
// after login, the network may not be ready yet.
var startCheckWaits = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

// retry calls try after each wait until it succeeds or ctx ends.
func retry(ctx context.Context, waits []time.Duration, try func() error) (e error) {
	for _, wait := range waits {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		if e = try(); e == nil {
			return nil
		}
	}
	return e
}

// installation is what an update replaces.
type installation struct {
	exe     string   // running executable
	dir     string   // folder of the targets
	targets []string // names in dir; the archive uses the same names
	source  string   // archive name of a single renamed binary, or empty
}

func (i installation) isApp() bool { return strings.HasSuffix(i.targets[0], ".app") }

func findInstallation(exe string) (installation, error) {
	exe, e := filepath.EvalSymlinks(exe)
	if e != nil {
		return installation{}, e
	}
	dir, name := filepath.Split(exe)
	dir = filepath.Clean(dir)
	switch runtime.GOOS {
	case "darwin":
		if contents := filepath.Dir(dir); filepath.Base(dir) == "MacOS" && filepath.Base(contents) == "Contents" {
			app := filepath.Dir(contents)
			if strings.HasSuffix(app, ".app") {
				return installation{exe, filepath.Dir(app), []string{filepath.Base(app)}, "mikeTOTP.app"}, nil
			}
		}
	case "linux":
		if dir == "/usr/bin" {
			return installation{}, errors.New("installed from a package; install the new RPM or .deb instead")
		}
	case "windows":
		i := installation{exe: exe, dir: dir}
		known := false
		for _, n := range []string{"mikeTOTP.exe", "mikeTOTP-tray.exe"} {
			if strings.EqualFold(n, name) {
				known = true
			}
			if _, e := os.Stat(filepath.Join(dir, n)); e == nil {
				i.targets = append(i.targets, n)
			}
		}
		if !known {
			return installation{}, errors.New("the program was renamed; download the new version instead")
		}
		return i, nil
	}
	return installation{exe, dir, []string{name}, "mikeTOTP"}, nil
}

// installUpdate downloads, checks and installs a release. The running process
// keeps the old version until it restarts.
func installUpdate(ctx context.Context, s Store, i installation, version string) error {
	unlock, e := s.lock("update")
	if e != nil {
		return e
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	// Same folder as the target, so that the final step is only a rename.
	staging, e := os.MkdirTemp(i.dir, stagingPrefix)
	if e != nil {
		return userErrorf("cannot write to %s", i.dir)
	}
	// Windows cannot delete the running program; cleanUpdates does it later.
	defer os.RemoveAll(staging)

	name := fmt.Sprintf("mikeTOTP-%s-%s-%s", version, runtime.GOOS, runtime.GOARCH)
	files := updateBase + "/download/" + version + "/"
	sums, _, e := fetch(ctx, files+"SHA256SUMS.txt", 1<<20)
	if e != nil {
		return e
	}
	want := checksum(string(sums), name+".zip")
	if want == "" {
		return userErrorf("%s has no download for this system", version)
	}
	data, _, e := fetch(ctx, files+name+".zip", maxDownload)
	if e != nil {
		return e
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
		return errors.New("the download does not match its checksum")
	}
	if e = unzip(data, staging); e != nil {
		return e
	}
	fresh := filepath.Join(staging, name)
	if e = checkUpdate(ctx, i, fresh, version); e != nil {
		return e
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return i.swap(fresh, staging)
}

func checksum(sums, file string) string {
	for line := range strings.Lines(sums) {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == file {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

func unzip(data []byte, dir string) error {
	r, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return errors.New("the download is not a valid ZIP")
	}
	left := int64(4 * maxDownload)
	for _, f := range r.File {
		// Older Windows tools write backslashes.
		name := filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))
		if !filepath.IsLocal(name) {
			return errors.New("the download contains an unsafe path")
		}
		target := filepath.Join(dir, name)
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, `\`) {
			if e = os.MkdirAll(target, 0755); e != nil {
				return e
			}
			continue
		}
		if !f.Mode().IsRegular() {
			return errors.New("the download contains an unexpected file type")
		}
		if e = os.MkdirAll(filepath.Dir(target), 0755); e != nil {
			return e
		}
		n, e := extract(f, target, left)
		if e != nil {
			return e
		}
		left -= n
	}
	return nil
}

func extract(f *zip.File, target string, limit int64) (int64, error) {
	in, e := f.Open()
	if e != nil {
		return 0, e
	}
	defer in.Close()
	mode := os.FileMode(0644)
	if f.Mode()&0111 != 0 {
		mode = 0755
	}
	out, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if e != nil {
		return 0, e
	}
	n, e := io.Copy(out, io.LimitReader(in, limit+1))
	if ce := out.Close(); e == nil {
		e = ce
	}
	if e == nil && n > limit {
		e = errors.New("the download is too large")
	}
	return n, e
}

// checkUpdate makes sure the new version starts on this computer.
func checkUpdate(ctx context.Context, i installation, fresh, version string) error {
	exe := filepath.Join(fresh, "mikeTOTP")
	if runtime.GOOS == "windows" {
		exe += ".exe" // the tray program prints nothing
	}
	if i.isApp() {
		app := filepath.Join(fresh, i.source)
		if e := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", app).Run(); e != nil {
			return errors.New("the new app is damaged")
		}
		exe = filepath.Join(app, "Contents", "MacOS", "mikeTOTP")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, exe, "version").Output()
	if f := strings.Fields(string(out)); e != nil || len(f) < 2 || f[1] != version {
		return errors.New("the new version does not start on this computer")
	}
	return nil
}

// swap puts the new files in place, or restores the old ones if that fails.
func (i installation) swap(fresh, staging string) (e error) {
	type move struct{ from, to string }
	var done []move
	rename := func(from, to string) error {
		if e := os.Rename(from, to); e != nil {
			return e
		}
		done = append(done, move{from, to})
		return nil
	}
	defer func() {
		if e == nil {
			return
		}
		e = userErrorf("could not replace the old version: %w", e)
		for n := len(done) - 1; n >= 0; n-- {
			if re := os.Rename(done[n].to, done[n].from); re != nil {
				e = errors.Join(e, re)
			}
		}
	}()
	for n, target := range i.targets {
		source := i.source
		if source == "" {
			source = target
		}
		source = filepath.Join(fresh, source)
		if _, e = os.Stat(source); e != nil {
			return e
		}
		current := filepath.Join(i.dir, target)
		if e = rename(current, filepath.Join(staging, "old-"+strconv.Itoa(n))); e != nil {
			return e
		}
		if e = rename(source, current); e != nil {
			return e
		}
	}
	return nil
}

// cleanUpdates removes what an earlier update could not delete.
func cleanUpdates(s Store) {
	exe, e := os.Executable()
	if e != nil {
		return
	}
	i, e := findInstallation(exe)
	if e != nil {
		return
	}
	unlock, e := s.lock("update")
	if e != nil {
		return // an update is running
	}
	defer unlock()
	entries, _ := os.ReadDir(i.dir)
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), stagingPrefix) {
			_ = os.RemoveAll(filepath.Join(i.dir, entry.Name()))
		}
	}
}

// startAgain opens the updated tray, which waits for this one to exit.
func (i installation) startAgain() error {
	if i.isApp() {
		return exec.Command("/usr/bin/open", "-n", filepath.Join(i.dir, i.targets[0]), "--args", "tray", afterUpdate).Run()
	}
	cmd := exec.Command(i.exe, "tray", afterUpdate)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Start()
}

const afterUpdate = "--after-update"

// lockTray waits for the previous tray to exit after an update.
func (s Store) lockTray(ctx context.Context, wait time.Duration) (func(), error) {
	end := time.Now().Add(wait)
	for {
		unlock, e := s.lock("tray")
		if e == nil || !time.Now().Before(end) {
			return unlock, e
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func updateCLI(ctx context.Context, s Store) error {
	version, e := latestVersion(ctx)
	if e != nil {
		return e
	}
	if !newerVersion(version, currentVersion()) {
		fmt.Println("mikeTOTP is up to date:", currentVersion())
		return nil
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	i, e := findInstallation(exe)
	if e != nil {
		return fmt.Errorf("%s is available: %w\n%s/tag/%s", version, e, updateBase, version)
	}
	fmt.Printf("Installing %s (current: %s)…\n", version, currentVersion())
	if e = installUpdate(ctx, s, i, version); e != nil {
		return e
	}
	fmt.Println("Updated. Quit and reopen a running tray to use the new version.")
	return nil
}
