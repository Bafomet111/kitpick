package main

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func write(t *testing.T, path, data string) {
	t.Helper()
	check(t, os.WriteFile(path, []byte(data), 0700))
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, e := os.ReadFile(path)
	check(t, e)
	return string(b)
}

func setup(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	write(t, join(home, "brew"), `#!/bin/sh
echo "$@" >> "$HOME/log"
case "$1 $2" in
 "--cellar ") echo "$HOME/Cellar";;
 "info --json=v2")
 if [ "$3" = --installed ]; then echo "$CATALOG"
 else echo '{"formulae":[{"name":"jq","tap":"homebrew/core","homepage":"https://github.com/jqlang/jq"}]}'
 fi;;
 "search --formula") echo "jq other";;
 "search --cask") echo "firefox";;
 "list --formula") echo jq;;
 *) exit "${FAIL:-0}";;
esac
`)
	t.Setenv("CATALOG", `{"formulae":[],"casks":[]}`)
	t.Setenv("FAIL", "0")
	return home
}

func call(t *testing.T, args ...string) { t.Helper(); check(t, run(args)) }

func reject(t *testing.T, args ...string) {
	t.Helper()
	if run(args) == nil {
		t.Fatal("unexpected success", args)
	}
}

func registry(t *testing.T, home string) *database {
	t.Helper()
	call(t, "list")
	db, e := openDB(join(home, ".toolbox/state.db"))
	check(t, e)
	t.Cleanup(db.close)
	return db
}

func TestLocalProtection(t *testing.T) {
	home := setup(t)
	src := join(home, "demo")
	dst := join(home, ".toolbox/bin/demo")
	write(t, src, "original")
	reject(t, "install", src, "--name", "../demo")
	reject(t, "install", src)
	call(t, "install", src, "--yes")
	call(t, "info", "demo")
	reject(t, "install", src)
	call(t, "remove", "demo", "--dry-run")
	write(t, dst, "changed")
	reject(t, "remove", "demo", "--yes")
	check(t, os.Remove(dst))
	check(t, os.Symlink(src, dst))
	reject(t, "remove", "demo", "--yes")
	check(t, os.Remove(dst))
	call(t, "remove", "demo", "--yes")
	call(t, "install", src, "--yes")
	call(t, "remove", "demo", "--yes")
	if exists(dst) || read(t, src) != "original" {
		t.Fatal("wrong file removed")
	}
}

func TestLegacyPipRollback(t *testing.T) {
	home := setup(t)
	db := registry(t, home)
	env := join(home, ".toolbox/venvs/My_Pkg")
	link := join(home, ".toolbox/bin/demo")
	check(t, os.MkdirAll(env, 0700))
	check(t, os.Symlink(join(env, "bin/demo"), link))
	check(t, db.exec("INSERT INTO packages VALUES('My_Pkg','pip')"))
	check(t, db.exec("INSERT INTO scripts VALUES('My_Pkg','demo')"))
	check(t, db.exec("CREATE TRIGGER fail BEFORE DELETE ON packages BEGIN SELECT RAISE(ABORT,'fail'); END"))
	reject(t, "install", "--pip", "my.pkg", "--dry-run")
	reject(t, "remove", "demo", "--yes")
	if !exists(env) || !exists(link) {
		t.Fatal("failed rollback")
	}
	check(t, db.exec("DROP TRIGGER fail"))
	check(t, os.Remove(link))
	write(t, link, "keep")
	call(t, "remove", "my-pkg", "--yes")
	if exists(env) || read(t, link) != "keep" {
		t.Fatal("unsafe cleanup")
	}
}

func TestBrewOwnerAndFailure(t *testing.T) {
	home := setup(t)
	db := registry(t, home)
	reject(t, "install", "jq", "--owner", "other", "--yes")
	call(t, "install", "jq", "--owner", "jqlang", "--yes")
	log := join(home, "log")
	if !strings.Contains(read(t, log), "install --formula homebrew/core/jq") {
		t.Fatal("missing install")
	}
	check(t, db.exec("UPDATE origins SET origin='changed'"))
	reject(t, "install", "jq", "--yes")
	t.Setenv("FAIL", "7")
	reject(t, "remove", "jq", "--yes")
	rows, e := db.query("SELECT action FROM events")
	check(t, e)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	t.Setenv("FAIL", "0")
	call(t, "remove", "jq", "--yes")
}

func TestRemovalConsent(t *testing.T) {
	home := setup(t)
	p := join(home, "Cellar/node/22/bin")
	check(t, os.MkdirAll(p, 0700))
	write(t, join(p, "npm"), "")
	check(t, os.Symlink(join(p, "npm"), join(home, "npm")))
	t.Setenv("CATALOG", `{"formulae":[{"name":"node","installed":[{"version":"22"}]}],"casks":[]}`)
	reject(t, "remove", "npm")
	call(t, "remove", "npm", "--dry-run")
	c := cli{options: options{cmd: "remove", item: "npm"}, root: join(home, ".toolbox"), interactive: true}
	c.bin = join(c.root, "bin")
	for _, answer := range []string{"\n", "нет\n", "да\n"} {
		c.input = bufio.NewReader(strings.NewReader(answer))
		check(t, c.run())
		if strings.Contains(read(t, join(home, "log")), "uninstall --formula node") != (answer == "да\n") {
			t.Fatal("wrong confirmation", answer)
		}
	}
	t.Setenv("CATALOG", `{"formulae":[{"name":"demo"}],"casks":[{"token":"demo","name":["Demo"]}]}`)
	reject(t, "remove", "demo", "--yes")
	c.item = "demo"
	c.input = bufio.NewReader(strings.NewReader("2\ny\n"))
	check(t, c.run())
	if !strings.Contains(read(t, join(home, "log")), "uninstall --cask demo") {
		t.Fatal("wrong selection")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCatalogs(t *testing.T) {
	home := setup(t)
	write(t, join(home, "pdtm"), `#!/bin/sh
case "$1" in
 -duc) echo "1. jq (not installed)"; echo "2. jqextra (not supported)"; echo changed > "$HOME/.zshrc";;
 -sp) echo "[INF] Path: $HOME/bin" >&2;;
 -i) /bin/mkdir -p "$HOME/bin"; /usr/bin/touch "$HOME/bin/$2"; /bin/chmod +x "$HOME/bin/$2";;
 -r) /bin/rm "$HOME/bin/$2";;
esac
`)
	old := client.Transport
	defer func() { client.Transport = old }()
	client.Transport = transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"info":{"version":"1","summary":"Demo"}}`))}, nil
	})
	call(t, "search", "jq")
	reject(t, "install", "jq", "--yes")
	if exists(join(home, ".zshrc")) {
		t.Fatal("catalog modified profile")
	}
	client.Transport = transport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })
	reject(t, "install", "jq", "--yes")
	call(t, "install", "--pdtm", "demo", "--yes")
	call(t, "info", "demo")
	call(t, "remove", "demo", "--yes")
	if exists(join(home, "bin/demo")) {
		t.Fatal("PDTM file remains")
	}
}

func TestLocksAndPaths(t *testing.T) {
	home := setup(t)
	registry(t, home)
	c := cli{root: join(home, ".toolbox")}
	lock, e := c.lock("My_Pkg")
	check(t, e)
	defer lock.Close()
	reject(t, "install", "--pip", "my.pkg", "--yes")
	call(t, "install", join(home, "brew"), "--name", "other", "--yes")
	reject(t, "list", "--brew", "--pdtm")
	reject(t, "remove", "--", "--help", "--yes")
	check(t, os.Symlink(home, join(c.root, "venvs")))
	reject(t, "install", "--pip", "demo", "--dry-run")
}
