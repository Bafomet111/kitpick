package main

import (
	"strings"
	"testing"
)

func TestSystemManagers(t *testing.T) {
	for _, kind := range systemKinds {
		t.Run(kind, func(t *testing.T) {
			home := setup(t)
			write(t, join(home, "sudo"), "#!/bin/sh\nexec \"$@\"\n")
			tools := map[string][]string{"apt": {"apt-get", "apt-cache", "dpkg-query"}, "dnf": {"dnf", "rpm"}, "pacman": {"pacman"}}
			for _, tool := range tools[kind] {
				write(t, join(home, tool), `#!/bin/sh
case "$*" in
 "policy demo") echo " Candidate: 2";;
 "pkgnames"|"-Slq"|"-q repoquery --available"*) echo demo;;
 "-Q"|"-W "*|"-qa "*) if [ -f "$HOME/pkg" ]; then read version < "$HOME/pkg"; echo "demo $version installed"; fi;;
 "-Qu") echo "demo 1 -> 2";;
 "-s install --only-upgrade demo") echo "Inst demo [1] (2 repo)";;
 "-q repoquery --upgrades"*) echo "demo 2";;
 "show demo"|"info demo"|"-Si demo") echo "demo package";;
 "install -y demo"|"install --only-upgrade -y demo"|"upgrade -y demo"|"-S --needed --noconfirm demo")
 echo change >> "$HOME/changes"
 [ "$FAIL" = 0 ] || exit 1
 if [ -f "$HOME/pkg" ]; then echo 2; else echo 1; fi > "$HOME/next"
 /bin/mv "$HOME/next" "$HOME/pkg";;
 "remove -y demo"|"-R --noconfirm demo") /bin/rm "$HOME/pkg";;
 *) exit 3;;
esac
`)
			}
			flag := "--" + kind
			opts, err := systemMatches("demo")
			check(t, err)
			if len(opts) != 1 || opts[0].kind != kind {
				t.Fatal(opts)
			}
			call(t, "search", flag, "dem")
			call(t, "install", flag, "demo", "--dry-run")
			if exists(join(home, "changes")) || exists(join(home, ".toolbox")) {
				t.Fatal("preview modified state")
			}
			reject(t, "install", flag, "--owner", "bad", "demo")
			t.Setenv("FAIL", "1")
			reject(t, "install", flag, "demo", "--yes")
			reject(t, "outdated", "demo")
			t.Setenv("FAIL", "0")
			call(t, "install", flag, "demo", "--yes")
			call(t, "doctor")
			call(t, "info", "demo")
			call(t, "list", flag)
			desc, err := systemUpdate(kind, "demo")
			check(t, err)
			if desc != "1 → 2" {
				t.Fatal(desc)
			}
			call(t, "update", "demo", "--dry-run")
			call(t, "update", "demo", "--yes")
			if strings.Count(read(t, join(home, "changes")), "change") != 3 {
				t.Fatal("wrong transaction count")
			}
			call(t, "remove", "demo", "--dry-run")
			call(t, "remove", "demo", "--yes")
			reject(t, "outdated", "demo")
			write(t, join(home, "pkg"), "external")
			reject(t, "remove", "demo", "--yes")
			call(t, "remove", flag, "demo", "--yes")
		})
	}
}
