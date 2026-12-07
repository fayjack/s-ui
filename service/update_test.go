package service

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alireza0/s-ui/config"
)

type updateRoundTripFunc func(*http.Request) (*http.Response, error)

func (f updateRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestLocalUpdateModeDoesNotCheckOrUpgrade(t *testing.T) {
	t.Setenv("SUI_UPDATE_MODE", "local")
	transport := http.DefaultTransport
	http.DefaultTransport = updateRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("local update mode made an HTTP request")
		return nil, errors.New("network is disabled in this test")
	})
	t.Cleanup(func() { http.DefaultTransport = transport })

	// An online result cached before switching to local mode must be ignored.
	updateCache.Lock()
	oldInfo, oldCheckedAt, oldTTL := updateCache.info, updateCache.checkedAt, updateCache.ttl
	updateCache.info = UpdateInfo{Latest: "999.0.0", HasUpdate: true, Method: UpdateSystemd}
	updateCache.checkedAt, updateCache.ttl = time.Now(), time.Hour
	updateCache.Unlock()
	t.Cleanup(func() {
		updateCache.Lock()
		updateCache.info, updateCache.checkedAt, updateCache.ttl = oldInfo, oldCheckedAt, oldTTL
		updateCache.Unlock()
	})

	s := &UpdateService{}
	info := s.CheckUpdate()
	if info.HasUpdate || info.Current != config.GetVersion() || info.Latest != info.Current || info.Method != UpdateManual || info.URL != "" {
		t.Fatalf("unexpected local update result: %+v", info)
	}
	updateCache.Lock()
	updateCache.checkedAt = time.Time{}
	updateCache.Unlock()
	if info = s.CheckUpdate(); info.HasUpdate || info.Latest != config.GetVersion() {
		t.Fatalf("unexpected uncached local update result: %+v", info)
	}
	if err := s.Upgrade(); err == nil {
		t.Fatal("local update mode allowed an online upgrade")
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"1.6.7", "1.6.6", true},
		{"v1.7.0", "1.6.6", true},
		{"1.10.0", "1.9.9", true},
		{"1.6.6", "1.6.6", false},
		{"1.6.5", "1.6.6", false},
		{"1.6.6.1", "1.6.6", true},
		{"1.6", "1.6.0", false},
		{"1.7.0-beta", "1.6.6", false},
		{"", "1.6.6", false},
		{"1.6.7", "dev", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.latest, tc.current); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sums := "aaa  s-ui-linux-amd64.tar.gz\nBBB *s-ui-linux-arm64.tar.gz\nccc  s-ui-windows-amd64.zip\n"
	if got := checksumFor(sums, "s-ui-linux-amd64.tar.gz"); got != "aaa" {
		t.Errorf("plain entry = %q", got)
	}
	if got := checksumFor(sums, "s-ui-linux-arm64.tar.gz"); got != "bbb" {
		t.Errorf("binary entry = %q", got)
	}
	if got := checksumFor(sums, "s-ui-linux-386.tar.gz"); got != "" {
		t.Errorf("missing entry = %q", got)
	}
}

func TestExtractReleaseIgnoresOtherPaths(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "r.tar.gz")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{
		"s-ui/sui":          "bin",
		"s-ui/s-ui.sh":      "sh",
		"../sui":            "evil",
		"s-ui/../../x":      "evil",
		"other/s-ui.sh":     "evil",
		"s-ui/s-ui.service": "unit",
	} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	f.Close()

	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0700)
	if err := extractRelease(archive, out); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 3 {
		t.Fatalf("extracted %d files, want 3", len(entries))
	}
	if b, _ := os.ReadFile(filepath.Join(out, "sui")); string(b) != "bin" {
		t.Errorf("sui = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "s-ui.sh")); string(b) != "sh" {
		t.Errorf("s-ui.sh = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); err == nil {
		t.Error("an entry escaped the destination")
	}
}

func TestReleaseTagPattern(t *testing.T) {
	for tag, want := range map[string]bool{"v1.6.7": true, "1.7.0": true, "v1.7.0-beta": false, "v1;rm": false, "": false} {
		if got := releaseTagPattern.MatchString(tag); got != want {
			t.Errorf("tag %q: got %v, want %v", tag, got, want)
		}
	}
}
