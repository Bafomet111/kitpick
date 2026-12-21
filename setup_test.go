package main

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func TestSetupComponents(t *testing.T) {
	home := setup(t)
	write(t, join(home, "python3"), `#!/bin/sh
if [ ! -f "$HOME/python-ready" ]; then echo pip; echo ensurepip; fi
`)
	write(t, join(home, "brew"), `#!/bin/sh
echo "$*" >> "$HOME/changes"
[ "$*" = "install python" ] || exit 1
echo done > "$HOME/python-ready"
`)
	check(t, os.Mkdir(join(home, "tools"), 0700))
	t.Setenv("PATH", join(home, "tools")+":"+home)
	write(t, join(home, "tools", "go"), `#!/bin/sh
[ "$1" = install ] || exit 1
echo "$*" >> "$HOME/changes"
echo '#!/bin/sh' > "$GOBIN/pdtm"
/bin/chmod +x "$GOBIN/pdtm"
`)
	reject(t, "setup", "--brew", "--pip")
	reject(t, "setup", "--apt")
	reject(t, "setup", "extra")
	call(t, "setup", "--full", "--dry-run")
	c := cli{interactive: true, input: bufio.NewReader(strings.NewReader("n\n"))}
	if c.requireComponent("pip") == nil {
		t.Fatal("continued after decline")
	}
	if exists(join(home, "changes")) || exists(join(home, ".kitpick")) {
		t.Fatal("preview or decline wrote state")
	}
	call(t, "setup", "--full", "--yes")
	call(t, "setup", "--full", "--yes")
	if got := read(t, join(home, "changes")); got != "install python\ninstall "+pdtmModule+"\n" {
		t.Fatal(got)
	}
	if !executable(join(home, "go", "bin", "pdtm")) {
		t.Fatal("missing pdtm")
	}
}

func TestSetupFailure(t *testing.T) {
	home := setup(t)
	write(t, join(home, "python3"), "#!/bin/sh\necho venv\n")
	reject(t, "setup", "--pip", "--yes")
	if _, e := os.Stat(join(home, ".kitpick")); !os.IsNotExist(e) {
		t.Fatal("setup created registry")
	}
}
