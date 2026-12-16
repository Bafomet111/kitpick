package main

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestLocalUpdate(t *testing.T) {
	home := setup(t)
	src := join(home, "demo")
	dst := join(home, ".toolbox/bin/demo")
	write(t, src, "1")
	call(t, "install", src, "--dry-run")
	call(t, "update", "--dry-run")
	if exists(join(home, ".toolbox")) {
		t.Fatal("preview created state")
	}
	call(t, "install", src, "--yes")
	write(t, src, "2")
	call(t, "doctor")
	call(t, "outdated")
	call(t, "update", "demo", "--dry-run")
	if read(t, dst) != "1" {
		t.Fatal("preview modified file")
	}
	call(t, "update", "--yes")
	if read(t, dst) != "2" {
		t.Fatal("not updated")
	}
	write(t, dst, "keep")
	reject(t, "doctor")
	reject(t, "update", "demo", "--yes")
	if read(t, dst) != "keep" {
		t.Fatal("modified file overwritten")
	}
}

func TestManagerFailures(t *testing.T) {
	home := setup(t)
	db := registry(t, home)
	call(t, "install", join(home, "brew"), "--name", "demo", "--yes")
	t.Setenv("CATALOG", "invalid")
	reject(t, "remove", "demo", "--yes")
	call(t, "remove", "demo", "--local", "--yes")
	write(t, join(home, "pdtm"), "#!/bin/sh\necho \"$@\" >> \"$HOME/log\"\necho \"$HOME/bin\"\n")
	check(t, db.exec("INSERT INTO packages VALUES('missing','pdtm')"))
	call(t, "remove", "missing", "--pdtm", "--yes")
	rows, e := db.query("SELECT name FROM packages")
	check(t, e)
	if len(rows) != 0 || strings.Contains(read(t, join(home, "log")), "-r missing") {
		t.Fatal("unexpected removal")
	}
}

func TestInstallChoices(t *testing.T) {
	home := setup(t)
	old := client.Transport
	defer func() { client.Transport = old }()
	client.Transport = transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"info":{"version":"1"}}`))}, nil
	})
	for _, broken := range []bool{false, true} {
		if broken {
			write(t, join(home, "brew"), "#!/bin/sh\nexit 1\n")
		}
		r, w, e := os.Pipe()
		check(t, e)
		stdout := os.Stdout
		os.Stdout = w
		err := run([]string{"install", "jq", "--dry-run"})
		os.Stdout = stdout
		check(t, w.Close())
		defer r.Close()
		if (err != nil) != broken {
			t.Fatal(err)
		}
		b, e := io.ReadAll(r)
		check(t, e)
		if !strings.Contains(string(b), "toolbox install --pip jq") {
			t.Fatal(string(b))
		}
		if !broken {
			line := "toolbox install --formula homebrew/core/jq"
			if !strings.Contains(string(b), line) {
				t.Fatal(string(b))
			}
		}
	}

}
func TestUpdates(t *testing.T) {
	home := setup(t)
	db := registry(t, home)
	check(t, db.exec("INSERT INTO packages VALUES ('jq','formula'),('demo','pip'),('tool','pdtm')"))
	check(t, db.exec("INSERT INTO origins VALUES ('jq','homebrew/core/jq','')"))
	write(t, join(home, "brew"), `#!/bin/sh
echo "$@" >> "$HOME/log"
case "$1" in
outdated) echo '{"formulae":[{"name":"jq","installed_versions":["1"],"current_version":"2"}],"casks":[]}' ;;
info) echo '{"formulae":[{"name":"jq","tap":"homebrew/core"}]}' ;;
esac
`)
	check(t, os.Mkdir(join(home, "bin"), 0700))
	write(t, join(home, "bin/tool"), "")
	write(t, join(home, "pdtm"), `#!/bin/sh
case "$1" in
-sp) echo "$HOME/bin";;
-duc) echo "1. tool (outdated) (1) ➡ (2)";;
-u) echo "$@" >> "$HOME/log";;
esac
`)
	env := join(home, ".toolbox/venvs/demo")
	check(t, os.MkdirAll(join(env, "bin"), 0700))
	write(t, join(env, "pyvenv.cfg"), "")
	write(t, join(env, "bin/demo"), "")
	write(t, join(env, "bin/python"), `#!/bin/sh
case "$*" in
*"list --outdated"*) echo '[{"name":"demo","version":"1","latest_version":"2"}]' ;;
*"-c "*) echo '["demo"]';;
*) echo "$@" >> "$HOME/log";;
esac
`)
	call(t, "doctor")
	call(t, "outdated")
	call(t, "update", "--dry-run")
	if strings.Contains(read(t, join(home, "log")), "upgrade") {
		t.Fatal("preview upgraded")
	}
	call(t, "update", "--yes")
	log := read(t, join(home, "log"))
	for _, s := range []string{"upgrade --formula homebrew/core/jq", "-u tool", "install --upgrade"} {
		if !strings.Contains(log, s) {
			t.Fatal(log)
		}
	}
	if !exists(join(home, ".toolbox/bin/demo")) {
		t.Fatal("missing script")
	}
	rows, e := db.query("SELECT action FROM events")
	check(t, e)
	if len(rows) != 3 {
		t.Fatal(rows)
	}
}
