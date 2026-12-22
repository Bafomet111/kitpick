package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

var systemKinds = []string{"apt", "dnf", "pacman"}

func systemKind(k string) bool { return slices.Contains(systemKinds, k) }

func systemPath(k string) string {
	tools := []string{k}
	if k == "apt" {
		tools = []string{"apt-get", "apt-cache", "dpkg-query"}
	}
	if k == "dnf" {
		tools = append(tools, "rpm")
	}
	var path string
	for _, tool := range tools {
		p, e := exec.LookPath(tool)
		if e != nil {
			return ""
		}
		if path == "" {
			path = p
		}
	}
	return path
}

func systemSources() []string {
	var found []string
	for _, k := range systemKinds {
		if systemPath(k) != "" {
			found = append(found, k)
		}
	}
	return found
}

// Keep manager output predictable when reading package metadata.
func querySystem(tool string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, e := cmd.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s: %w", tool, ctx.Err())
	}
	if exit, ok := e.(*exec.ExitError); ok {
		if tool == "pacman" && args[0] == "-Qu" && exit.ExitCode() == 1 && len(exit.Stderr) == 0 && len(out) == 0 {
			return "", nil
		}
		return "", fmt.Errorf("%s: %w %s", tool, e, strings.TrimSpace(string(exit.Stderr)))
	}
	return string(out), e
}

func installedSystem(k string) (map[string]string, error) {
	var raw string
	var e error
	switch k {
	case "apt":
		raw, e = querySystem("dpkg-query", "-W", "-f=${Package} ${Version} ${db:Status-Status}\\n")
	case "dnf":
		raw, e = querySystem("rpm", "-qa", "--qf", "%{NAME} %{VERSION}-%{RELEASE}\\n")
	case "pacman":
		raw, e = querySystem("pacman", "-Q")
	}
	if e != nil {
		return nil, e
	}
	pkgs := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || k == "apt" && (len(f) != 3 || f[2] != "installed") {
			continue
		}
		pkgs[f[0]] = f[1]
	}
	return pkgs, nil
}

func systemList(k, q string) error {
	pkgs, e := installedSystem(k)
	if e != nil {
		return e
	}
	var names []string
	for n := range pkgs {
		if matches(n, q) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		fmt.Println(title(n), pkgs[n])
	}
	return nil
}

func systemNames(k, q string, exact bool) ([]string, error) {
	var raw string
	var e error
	switch k {
	case "apt":
		if exact {
			raw, e = querySystem("apt-cache", "policy", q)
			for _, line := range strings.Split(raw, "\n") {
				f := strings.Fields(line)
				if len(f) == 2 && f[0] == "Candidate:" && f[1] != "(none)" {
					return []string{q}, nil
				}
			}
			return nil, e
		}
		raw, e = querySystem("apt-cache", "pkgnames")
	case "dnf":
		args := []string{"-q", "repoquery", "--available", "--queryformat", "%{name}\n"}
		if exact {
			args = append(args, q)
		}
		raw, e = querySystem("dnf", args...)
	case "pacman":
		raw, e = querySystem("pacman", "-Slq")
	}
	if e != nil {
		return nil, e
	}
	var names []string
	for _, n := range strings.Fields(raw) {
		if localName.MatchString(n) && (n == q || !exact && matches(n, q)) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func systemMatches(name string) ([]choice, error) {
	var opts []choice
	if !localName.MatchString(name) {
		return nil, nil
	}
	for _, k := range systemSources() {
		names, e := systemNames(k, name, true)
		if e != nil {
			return opts, e
		}
		if len(names) > 0 {
			opts = append(opts, choice{k, name, ""})
		}
	}
	return opts, nil
}

func systemInfo(k, name string) error {
	if !localName.MatchString(name) {
		return usageError(tr("Enter a system package name", "Укажите имя системного пакета"))
	}
	switch k {
	case "apt":
		return execute("", "apt-cache", "show", name)
	case "dnf":
		return execute("", "dnf", "info", name)
	default:
		return execute("", "pacman", "-Si", name)
	}
}

func systemUpdate(k, name string) (string, error) {
	pkgs, e := installedSystem(k)
	if e != nil {
		return "", e
	}
	if pkgs[name] == "" {
		return "", usageError(tr("Package missing · ", "Пакет отсутствует · ") + name)
	}
	var raw string
	switch k {
	case "apt":
		raw, e = querySystem("apt-get", "-s", "install", "--only-upgrade", name)
	case "dnf":
		raw, e = querySystem("dnf", "-q", "repoquery", "--upgrades", "--queryformat", "%{name} %{evr}\n", name)
	case "pacman":
		raw, e = querySystem("pacman", "-Qu")
	}
	if e != nil {
		return "", e
	}
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Fields(line)
		if k == "apt" {
			if len(f) >= 4 && f[0] == "Inst" && f[1] == name {
				return pkgs[name] + " → " + strings.TrimPrefix(f[3], "("), nil
			}
		} else if len(f) >= 2 && f[0] == name {
			return pkgs[name] + " → " + f[len(f)-1], nil
		}
	}
	return "", nil
}

func (c *cli) systemCommand(k, action, name string) []string {
	args := []string{k}
	switch k {
	case "apt":
		args = []string{"apt-get", action}
		if action == "update" {
			args = []string{"apt-get", "install", "--only-upgrade"}
		}
		if c.yes {
			args = append(args, "-y")
		}
	case "dnf":
		if action == "update" {
			action = "upgrade"
		}
		args = append(args, action)
		if c.yes {
			args = append(args, "-y")
		}
	case "pacman":
		if action == "remove" {
			args = append(args, "-R")
		} else {
			args = append(args, "-S", "--needed")
		}
		if c.yes {
			args = append(args, "--noconfirm")
		}
	}
	if os.Geteuid() != 0 {
		args = append([]string{"sudo"}, args...)
	}
	return append(args, name)
}

func runSystem(args []string, k, name string, remove bool, previous string) error {
	if e := execute("", args[0], args[1:]...); e != nil {
		return e
	}
	pkgs, e := installedSystem(k)
	if e != nil {
		return e
	}
	if remove && pkgs[name] != "" || !remove && (pkgs[name] == "" || pkgs[name] == previous) {
		return usageError(tr("Package manager did not confirm the change · ", "Менеджер не подтвердил изменение · ") + name)
	}
	return nil
}
