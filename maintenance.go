package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type entry struct{ name, kind, ref, hash string }

func (c *cli) inventory() ([]entry, error) {
	rows, e := c.db.query("SELECT name,'local',source,hash FROM apps UNION ALL SELECT name,kind,coalesce(ref,name),'' FROM packages LEFT JOIN origins USING(name) ORDER BY 1")
	if e != nil {
		return nil, e
	}
	var items []entry
	for _, r := range rows {
		p := entry{r[0], r[1], r[2], r[3]}
		if systemKind(p.kind) && !localName.MatchString(p.name) {
			return nil, usageError(tr("Invalid system package name", "Некорректное имя системного пакета"))
		}
		if c.item != "" && c.item != p.name && !(p.kind == "pip" && canonical(c.item) == canonical(p.name)) {
			continue
		}
		if !valid.MatchString(p.name) || (p.kind == "local" || p.kind == "pdtm") && !localName.MatchString(p.name) || p.kind != "local" && !valid.MatchString(p.ref) {
			return nil, usageError(tr("Invalid registry entry", "Некорректная запись реестра"))
		}
		items = append(items, p)
	}
	if c.item != "" && len(items) != 1 {
		return nil, usageError(tr("Specify one registered name from kitpick list", "Укажите одно зарегистрированное имя из list"))
	}
	return items, nil
}

func (c *cli) doctor() error {
	rows, e := c.db.query("PRAGMA quick_check")
	if e != nil {
		return e
	}
	if len(rows) != 1 || rows[0][0] != "ok" {
		return fmt.Errorf(tr("SQLite check failed · %v", "Ошибка проверки SQLite · %v"), rows)
	}
	items, e := c.inventory()
	if e != nil {
		return e
	}
	var issues []error
	report := func(name, msg string) { issues = append(issues, fmt.Errorf("%s · %s", name, msg)) }
	if !slices.Contains(filepath.SplitList(os.Getenv("PATH")), c.bin) {
		fmt.Println(tr("Missing from PATH ·", "В PATH отсутствует"), c.bin)
	}
	for _, manager := range []string{"brew", "pdtm", "python3"} {
		path, _ := exec.LookPath(manager)
		if manager != "python3" {
			path = binary(manager)
		}
		fmt.Println(manager, "·", first(path, tr("not found", "не найден")))
	}
	for _, k := range systemSources() {
		fmt.Println(k, "·", systemPath(k))
	}
	reportPython()
	var data brewData
	var checked bool
	var brewErr error
	var pdDir string
	var pdErr error
	for _, p := range items {
		switch p.kind {
		case "apt", "dnf", "pacman":
			pkgs, err := installedSystem(p.kind)
			if systemPath(p.kind) == "" {
				report(p.name, tr("not found · ", "не найден ")+p.kind)
			} else if err != nil {
				report(p.name, err.Error())
			} else if pkgs[p.name] == "" {
				report(p.name, tr("package missing", "пакет отсутствует"))
			}
		case "local":
			if state := status(join(c.bin, p.name), p.hash); state != fileOK {
				report(p.name, state.String())
			}
		case "pip":
			env, err := c.envPath(p.name)
			if err != nil {
				report(p.name, err.Error())
				continue
			}
			if !executable(join(env, "bin/python")) || !exists(join(env, "pyvenv.cfg")) {
				report(p.name, tr("broken environment", "повреждено окружение"))
			}
			scripts, err := c.scripts(p.name)
			if err != nil {
				return err
			}
			for _, s := range scripts {
				link := join(c.bin, s)
				dest, err := os.Readlink(link)
				if err != nil || dest != join(env, "bin", s) || !executable(link) {
					report(p.name, tr("check symlink ", "проверьте ссылку ")+link)
				}
			}
		case "pdtm":
			if pdDir == "" && pdErr == nil {
				pdDir, _, pdErr = pdtmFiles()
			}
			if pdErr != nil {
				report(p.name, pdErr.Error())
			} else if !executable(join(pdDir, p.name)) {
				report(p.name, tr("PDTM executable missing", "нет исполняемого файла PDTM"))
			}
		case "formula", "cask", "auto":
			if !checked {
				data, brewErr = brewInfo("--installed")
				checked = true
			}
			if brewErr != nil {
				report(p.name, brewErr.Error())
				continue
			}
			found := false
			for _, k := range brewKinds(p.kind) {
				for _, b := range data.items(k) {
					if p.ref == b.identifier() || p.ref == b.Tap+"/"+b.identifier() || p.ref == first(b.FullName, b.FullToken) {
						found = true
					}
				}
			}
			if !found {
				report(p.name, tr("missing from Homebrew", "нет в Homebrew"))
			}
		default:
			report(p.name, tr("unknown source", "неизвестный источник"))
		}
	}
	fmt.Println(tr("Entries checked ·", "Проверено записей ·"), len(items), tr("· errors ·", "· ошибок ·"), len(issues))
	return errors.Join(issues...)
}

func (c *cli) updates() error {
	items, e := c.inventory()
	if e != nil {
		return e
	}
	var failures []error
	brewOutdated := cachedBrewOutdated()
	count := 0
	for _, p := range items {
		description, err := c.available(p, brewOutdated)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s · %w", p.name, err))
			continue
		}
		if description == "" {
			continue
		}
		count++
		fmt.Printf("%s [%s] · %s\n", p.name, p.kind, description)
		if c.cmd != "update" || c.dry {
			continue
		}
		yes, err := c.confirm(tr("Update ", "Обновить ") + p.name)
		if err != nil {
			return err
		}
		if !yes {
			continue
		}
		if err = c.upgrade(p, description); err != nil {
			failures = append(failures, fmt.Errorf("%s · %w", p.name, err))
		}
	}
	if count == 0 && len(failures) == 0 {
		fmt.Println(tr("No updates available", "Нет доступных обновлений"))
	}
	return errors.Join(failures...)
}

var pdStatus = regexp.MustCompile(`(?m)^\s*\d+\.\s+([\w.+-]+)\s+\(([^)]+)\)([^\n]*)`)

func (c *cli) available(p entry, brewOutdated func() (string, error)) (string, error) {
	switch p.kind {
	case "apt", "dnf", "pacman":
		return systemUpdate(p.kind, p.name)
	case "local":
		if state := status(join(c.bin, p.name), p.hash); state != fileOK {
			return "", errors.New(state.String())
		}
		if !executable(p.ref) {
			return "", fmt.Errorf(tr("source unavailable · %s", "недоступен источник %s"), p.ref)
		}
		sum, e := digest(p.ref)
		if e != nil || sum == p.hash {
			return "", e
		}
		return p.ref + " · SHA256 " + sum, nil
	case "pdtm":
		dir, _, e := pdtmFiles()
		if e != nil {
			return "", e
		}
		if !executable(join(dir, p.name)) {
			return "", errors.New(tr("PDTM file missing", "нет файла PDTM"))
		}
		home, e := os.MkdirTemp("", "kitpick-")
		if e != nil {
			return "", e
		}
		defer os.RemoveAll(home)
		bin := join(home, "bin")
		if e = os.Mkdir(bin, 0700); e != nil {
			return "", e
		}
		if e = os.Symlink(join(dir, p.name), join(bin, p.name)); e != nil {
			return "", e
		}
		raw, e := pdtm(home, "-duc", "-nc", "-bp", bin)
		if e != nil {
			return "", e
		}
		for _, m := range pdStatus.FindAllStringSubmatch(raw, -1) {
			if m[1] != p.name {
				continue
			}
			switch m[2] {
			case "latest":
				return "", nil
			case "outdated":
				return first(clean(m[3]), tr("update available", "доступно обновление")), nil
			}
		}
		return "", errors.New(tr("PDTM could not determine the version", "PDTM не определил версию"))
	case "pip":
		env, e := c.envPath(p.name)
		if e != nil {
			return "", e
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, join(env, "bin/python"), "-I", "-m", "pip", "--isolated", "--disable-pip-version-check", "list", "--outdated", "--format=json", "--index-url", "https://pypi.org/simple")
		cmd.Dir = env
		var warnings strings.Builder
		cmd.Stderr = &warnings
		raw, e := cmd.Output()
		if e != nil {
			return "", e
		}
		var pkgs []struct {
			Name, Version string
			Latest        string `json:"latest_version"`
		}
		if e = json.Unmarshal(raw, &pkgs); e != nil {
			return "", e
		}
		for _, pkg := range pkgs {
			if canonical(pkg.Name) == canonical(p.name) {
				return pkg.Version + " → " + pkg.Latest, nil
			}
		}
		if strings.Contains(warnings.String(), "WARNING:") {
			return "", errors.New(tr("could not check PyPI", "не удалось проверить PyPI"))
		}
		return "", nil
	case "formula", "cask", "auto":
		raw, e := brewOutdated()
		if e != nil {
			return "", e
		}
		type outdated struct {
			Name      string
			Installed []string `json:"installed_versions"`
			Current   string   `json:"current_version"`
		}
		var data struct{ Formulae, Casks []outdated }
		if e = json.Unmarshal([]byte(raw), &data); e != nil {
			return "", e
		}
		if data.Formulae == nil && data.Casks == nil {
			return "", errors.New(tr("no Homebrew data", "нет данных Homebrew"))
		}
		pkgs := data.Formulae
		if p.kind == "cask" {
			pkgs = data.Casks
		} else if p.kind == "auto" {
			pkgs = append(pkgs, data.Casks...)
		}
		for _, pkg := range pkgs {
			if pkg.Name == p.ref || pkg.Name == filepath.Base(p.ref) && (p.ref == "homebrew/core/"+pkg.Name || p.ref == "homebrew/cask/"+pkg.Name) {
				return strings.Join(pkg.Installed, ", ") + " → " + pkg.Current, nil
			}
		}
		return "", nil
	}
	return "", usageError(tr("Unknown source", "Неизвестный источник"))
}

func (p entry) brewArgs(action string) []string {
	args := []string{action}
	if p.kind != "auto" {
		args = append(args, "--"+p.kind)
	}
	return append(args, p.ref)
}

func (c *cli) upgrade(p entry, description string) error {
	lock, e := c.lock(p.name)
	if e != nil {
		return e
	}
	defer lock.Close()
	items, e := c.inventory()
	if e != nil {
		return e
	}
	if !slices.Contains(items, p) {
		return usageError(tr("Entry changed. Run the command again", "Запись изменилась. Повторите команду"))
	}
	switch p.kind {
	case "local":
		return c.refreshLocal(p, description)
	case "apt", "dnf", "pacman":
		previous, _, _ := strings.Cut(description, " → ")
		e = runSystem(c.systemCommand(p.kind, "update", p.name), p.kind, p.name, false, previous)
	case "pip":
		return c.refreshPython(p.name)
	case "pdtm":
		e = execute("", binary("pdtm"), "-u", p.name)
	default:
		e = execute("", binary("brew"), p.brewArgs("upgrade")...)
	}
	if e != nil {
		return e
	}
	return c.db.record(p.kind+" update", p.name)
}

func (c *cli) refreshLocal(p entry, description string) error {
	dst := join(c.bin, p.name)
	if status(dst, p.hash) != fileOK {
		return usageError(tr("Copy changed", "Копия изменилась"))
	}
	return c.stage([]string{dst}, func() error {
		return c.copyLocal(p.name, p.ref, description)
	})
}

func pythonCommands(python, name string) ([]string, error) {
	const script = `from importlib.metadata import distribution
import sys,json
print(json.dumps([e.name for e in distribution(sys.argv[1]).entry_points if e.group in ('console_scripts','gui_scripts')]))`
	raw, e := exec.Command(python, "-I", "-c", script, name).Output()
	if e != nil {
		return nil, e
	}
	var names []string
	if e = json.Unmarshal(raw, &names); e != nil {
		return nil, e
	}
	slices.Sort(names)
	names = slices.Compact(names)

	for _, s := range names {
		if !scriptName.MatchString(s) {
			return nil, usageError(tr("Invalid command name", "Недопустимое имя команды"))
		}
	}
	return names, nil
}

func (c *cli) refreshPython(name string) error {
	env, e := c.envPath(name)
	if e != nil {
		return e
	}
	python := join(env, "bin/python")
	old, e := c.scripts(name)
	if e != nil {
		return e
	}
	if e = execute(env, python, "-I", "-m", "pip", "--isolated", "install", "--upgrade", "--index-url", "https://pypi.org/simple", name); e != nil {
		return e
	}
	names, e := pythonCommands(python, name)
	if e != nil {
		return e
	}
	var obsolete []string
	for _, s := range old {
		link := join(c.bin, s)
		if dest, err := os.Readlink(link); err == nil && dest == join(env, "bin", s) && !slices.Contains(names, s) {
			obsolete = append(obsolete, link)
		}
	}
	return c.stage(obsolete, func() (err error) {
		var added []string
		defer func() {
			if err != nil {
				for _, link := range added {
					os.Remove(link)
				}
			}
		}()
		changes := [][]string{{"DELETE FROM scripts WHERE project=?", name}}
		for _, s := range names {
			link, dest := join(c.bin, s), join(env, "bin", s)
			if current, _ := os.Readlink(link); current != dest {
				if err = os.Symlink(dest, link); err != nil {
					return err
				}
				added = append(added, link)
			}
			changes = append(changes, []string{"INSERT INTO scripts VALUES(?,?)", name, s})
		}
		return c.db.record("pip update", name, changes...)
	})
}

func cachedBrewOutdated() func() (string, error) {
	return sync.OnceValues(func() (string, error) { return brew("outdated", "--json=v2") })
}
