package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestSelfUpdateArgs(t *testing.T) {
	for _, arg := range []string{"version", "--version"} {
		o, err := parse([]string{arg})
		if err != nil || o.cmd != "version" {
			t.Fatal(o, err)
		}
	}
	o, err := parse([]string{"self-update", "--dry-run", "--yes"})
	if err != nil || !o.dry || !o.yes {
		t.Fatal(o, err)
	}
	for _, args := range [][]string{{"self-update", "jq"}, {"version", "--yes"}, {"self-update", "--brew"}} {
		if _, err := parse(args); err == nil {
			t.Fatal(args)
		}
	}
}

func TestSelfUpdateHomebrew(t *testing.T) {
	for _, path := range []string{
		"/opt/homebrew/Cellar/kitpick/1.2.0/bin/kitpick",
		"/home/linuxbrew/.linuxbrew/Cellar/kitpick/1.2.0_1/bin/kitpick",
		"/usr/local/Cellar/kitpick/1.2.0/bin/kitpick",
	} {
		for _, opts := range []options{{yes: true}, {dry: true}} {
			c := cli{options: opts}
			err := c.updateBinary(nil, path, "v1.2.0")
			if err == nil || !strings.Contains(err.Error(), "brew upgrade kitpick") {
				t.Fatalf("%s: %v", path, err)
			}
		}
	}
	for _, path := range []string{"/opt/homebrew/bin/kitpick", "/tmp/Cellar/other/1/bin/kitpick", "/home/user/.local/bin/kitpick"} {
		if brewBinary.MatchString(path) {
			t.Errorf("unexpected Homebrew match for %s", path)
		}
	}
}

func TestSelfUpdate(t *testing.T) {
	const tag = "v1.10.0"
	for _, tc := range []struct {
		name, current string
		requests      int
		fail          bool
	}{
		{"upgrade", "v1.9.9", 3, false},
		{"same", tag, 1, false},
		{"downgrade", "v2.0.0", 1, false},
		{"preview", "v1.0.0", 1, false},
		{"decline", "v1.0.0", 1, false},
		{"checksum", "v1.0.0", 3, true},
		{"truncated", "v1.0.0", 3, true},
		{"wrong-version", "v1.0.0", 3, true},
		{"unsafe-path", "v1.0.0", 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := join(dir, "kitpick")
			if err := os.WriteFile(path, []byte("original"), 0755); err != nil {
				t.Fatal(err)
			}
			version := tag
			if tc.name == "wrong-version" {
				version = "v0.0.1"
			}
			script := "#!/bin/sh\ntest \"$1\" = --version || exit 1\necho '" + versionLine(version) + " today'\n"
			entry := "kitpick"
			if tc.name == "unsafe-path" {
				entry = "../kitpick"
			}
			var data bytes.Buffer
			gz := gzip.NewWriter(&data)
			tw := tar.NewWriter(gz)
			if err := tw.WriteHeader(&tar.Header{Name: entry, Mode: 0755, Size: int64(len(script))}); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(tw, script); err != nil {
				t.Fatal(err)
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			if tc.name == "truncated" {
				data.Truncate(data.Len() - 4)
			}
			name := "kitpick-" + platform + ".tar.gz"
			base := "https://github.com/" + repo + "/releases/download/" + tag + "/"
			sums := fmt.Sprintf("%x  %s\n", sha256.Sum256(data.Bytes()), name)
			if tc.name == "checksum" {
				sums = "bad"
			}
			requests := 0
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				requests++
				var body string
				switch r.URL.String() {
				case "https://api.github.com/repos/" + repo + "/releases/latest":
					body = `{"tag_name":"v1.10.0"}`
				case base + "SHA256SUMS":
					body = sums
				case base + name:
					body = data.String()
				default:
					t.Fatal(r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			c := cli{options: options{dry: tc.name == "preview", yes: tc.name != "decline"}, interactive: true}
			if tc.name == "decline" {
				c.input = bufio.NewReader(strings.NewReader("n\n"))
			}
			err := c.updateBinary(client, path, tc.current)
			if (err != nil) != tc.fail || requests != tc.requests {
				t.Fatalf("requests=%d err=%v", requests, err)
			}
			want := "original"
			if tc.name == "upgrade" {
				want = script
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != want {
				t.Fatalf("binary=%q err=%v", got, err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
		})
	}
}

func TestGoInstallVersion(t *testing.T) {
	oldBuild, oldModule := buildVersion, moduleVersion
	defer func() { buildVersion, moduleVersion = oldBuild, oldModule }()
	buildVersion = "dev"
	info := &debug.BuildInfo{Main: debug.Module{Path: "github.com/" + repo, Version: "v1.2.3"}}
	moduleVersion = installedModuleVersion(info, true)
	if displayVersion() != "dev" {
		t.Fatal(displayVersion())
	}
	info.Main.Sum = "h1:test"
	moduleVersion = installedModuleVersion(info, true)
	if displayVersion() != "v1.2.3" {
		t.Fatal(displayVersion())
	}
	buildVersion = "v2.0.0"
	if displayVersion() != buildVersion {
		t.Fatal(displayVersion())
	}
}

func TestGoUpdate(t *testing.T) {
	home := setup(t)
	realHome, err := filepath.EvalSymlinks(home)
	check(t, err)
	path := join(home, "kitpick")
	write(t, path, "old")
	write(t, join(home, "go"), `#!/bin/sh
echo "$GOBIN $*" >> "$HOME/log"
exit "$FAIL"
`)
	c := cli{interactive: true, input: bufio.NewReader(strings.NewReader("n\n"))}
	check(t, c.updateGo(path))
	c.yes, c.dry = true, true
	check(t, c.updateGo(path))
	if exists(join(home, "log")) {
		t.Fatal("preview or decline ran go")
	}
	c.dry = false
	check(t, c.updateGo(path))
	if got := read(t, join(home, "log")); got != realHome+" install github.com/"+repo+"@latest\n" {
		t.Fatal(got)
	}
	t.Setenv("FAIL", "1")
	if c.updateGo(path) == nil {
		t.Fatal("ignored go install failure")
	}
}

func TestAPTUpdate(t *testing.T) {
	old := packageManager
	defer func() { packageManager = old }()
	packageManager = "apt"
	if err := (&cli{}).selfUpdate(); err == nil || !strings.Contains(err.Error(), "sudo apt update") {
		t.Fatal(err)
	}
}
