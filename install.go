package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func digest(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), e
}

type fileStatus string

const (
	fileOK            fileStatus = "ok"
	fileMissing       fileStatus = "missing"
	fileInaccessible  fileStatus = "inaccessible"
	fileSymlink       fileStatus = "replaced by a symlink"
	fileModified      fileStatus = "modified"
	fileNotExecutable fileStatus = "not executable"
)

func (s fileStatus) String() string {
	switch s {
	case fileMissing:
		return tr("missing", "отсутствует")
	case fileInaccessible:
		return tr("inaccessible", "недоступен")
	case fileSymlink:
		return tr("replaced by a symlink", "подменён")
	case fileModified:
		return tr("modified", "изменён")
	case fileNotExecutable:
		return tr("not executable", "нет прав на запуск")
	}
	return string(s)
}

func status(path, expected string) fileStatus {
	f, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return fileMissing
	}
	if e != nil {
		return fileInaccessible
	}
	if f.Mode()&os.ModeSymlink != 0 {
		return fileSymlink
	}
	if !f.Mode().IsRegular() {
		return fileModified
	}
	sum, e := digest(path)
	if e != nil || sum != expected {
		return fileModified
	}
	if !executable(path) {
		return fileNotExecutable
	}
	return fileOK
}

const packagesSQL = "SELECT name,kind,ref,origin FROM packages LEFT JOIN origins USING(name)"

func (c *cli) list() error {
	apps, e := c.db.query("SELECT name,source,hash FROM apps ORDER BY name")
	if e != nil {
		return e
	}
	for _, r := range apps {
		if matches(r[0], c.item) && localName.MatchString(r[0]) {
			fmt.Println(details(title(r[0]), status(join(c.bin, r[0]), r[2]).String(), r[1]))
		}
	}
	pkgs, e := c.db.query(packagesSQL + " ORDER BY name")
	if e != nil {
		return e
	}
	for _, r := range pkgs {
		if matches(r[0], c.item) {
			k := r[1]
			if k == "formula" || k == "cask" || k == "auto" {
				k = "brew/" + k
			}
			fmt.Println(strings.TrimSpace(title(r[0]) + " [" + k + "] " + r[2] + " " + r[3]))
		}
	}
	return nil
}

func (c *cli) local(name string, row []string) error {
	dst := join(c.bin, name)
	if c.cmd == "info" {
		fmt.Printf(tr("Path · %s\nSource · %s\nSHA256: %s\nStatus · %s\n", "Путь · %s\nИсточник · %s\nSHA256: %s\nСтатус · %s\n"), dst, row[0], row[1], status(dst, row[1]))
		return nil
	}
	path, e := filepath.Abs(c.item)
	if e != nil {
		return e
	}
	path, e = filepath.EvalSymlinks(path)
	if e != nil {
		return e
	}
	if !executable(path) {
		return usageError(tr("Expected an executable file", "Требуется исполняемый файл"))
	}
	if row != nil || exists(dst) {
		return usageError(tr("Already exists · ", "Уже существует ") + dst)
	}
	fmt.Println(tr("Copying ·", "Копирование ·"), path, "→", dst)
	if e = c.approveInstall(); e != nil || c.dry {
		return e
	}
	return c.copyLocal(name, path, "")
}

func (c *cli) copyLocal(name, path, expected string) error {
	dst := join(c.bin, name)
	src, e := os.Open(path)
	if e != nil {
		return e
	}
	defer src.Close()
	tmp, e := os.CreateTemp(c.root, ".install-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	_, e = io.Copy(io.MultiWriter(tmp, h), src)
	if e == nil {
		e = tmp.Chmod(0700)
	}
	err := tmp.Close()
	if e != nil {
		return e
	}
	if err != nil {
		return err
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))
	action := "install"
	if expected != "" {
		if expected != path+" · SHA256 "+sum {
			return usageError(tr("Source changed", "Источник изменился"))
		}
		action = "local update"
	}
	if e = os.Link(tmp.Name(), dst); e != nil {
		return e
	}
	statement := "INSERT INTO apps VALUES(?,?,?)"
	if expected != "" {
		statement += " ON CONFLICT(name) DO UPDATE SET hash=excluded.hash"
	}
	if e = c.db.record(action, name, []string{statement, name, path, sum}); e != nil {
		os.Remove(dst)
		return e
	}
	fmt.Println(tr("Installed", "Установлено"), dst)
	return nil
}

func (c *cli) installOrInfo() error {
	name := c.item
	local := c.cmd == "install" && c.source == "" && (c.name != "" || strings.Contains(name, "/") || exists(name))
	if local {
		name = first(c.name, filepath.Base(name))
		if c.owner != "" || !localName.MatchString(name) {
			return usageError(tr("Invalid filename or --owner", "Недопустимое имя файла или --owner"))
		}
	}
	if !valid.MatchString(name) {
		return usageError(tr("Invalid package name", "Недопустимое имя пакета"))
	}
	if c.cmd == "install" && !c.dry {
		lock, e := c.lock(name)
		if e != nil {
			return e
		}
		defer lock.Close()
	}
	apps, e := c.db.query("SELECT source,hash FROM apps WHERE name=?", name)
	if e != nil {
		return e
	}
	pkgs, e := c.db.query(packagesSQL)
	if e != nil {
		return e
	}
	saved := choice{}
	var aliases []string
	for _, p := range pkgs {
		if p[0] == name {
			saved = choice{p[1], p[2], p[3]}
		}
		if p[1] == "pip" && canonical(name) == canonical(p[0]) {
			aliases = append(aliases, p[0])
		}
	}
	if !local && len(apps) == 0 && saved.kind == "" && (c.source == "" || c.source == "pip") && len(aliases) > 0 {
		if len(aliases) > 1 {
			return usageError(tr("Use the exact name from kitpick list", "Укажите точное имя из list"))
		}
		name = aliases[0]
		saved.kind = "pip"
	}
	if local || len(apps) > 0 {
		if saved.kind != "" || !local && (c.cmd == "install" || c.source != "") {
			return usageError(tr("Name already used by another source", "Имя занято другим источником"))
		}
		var row []string
		if len(apps) > 0 {
			row = apps[0]
		}
		if !localName.MatchString(name) {
			return usageError(tr("Invalid filename", "Недопустимое имя файла"))
		}
		return c.local(name, row)
	}
	if c.cmd == "install" && c.source == "" && saved.kind != "" {
		fmt.Printf(tr("Saved source · %s · %s\nAll sources → kitpick search %s\nUpdate → kitpick update %s\n", "Сохранённый источник · %s · %s\nВсе источники → kitpick search %s\nОбновление → kitpick update %s\n"), saved.kind, first(saved.ref, name), name, name)
	}
	kind := c.source
	if kind == "" || kind == "brew" {
		kind = first(saved.kind, kind)
	}
	if saved.kind != "" && kind != saved.kind && !(saved.kind == "auto" && (kind == "formula" || kind == "cask")) || (kind == "pip" || kind == "pdtm" || systemKind(kind)) && (c.source == "brew" || c.owner != "") {
		return usageError(tr("Name already used by another source", "Имя занято другим источником"))
	}
	if c.cmd == "install" {
		manager := kind
		if c.owner != "" || kind == "formula" || kind == "cask" || kind == "auto" {
			manager = "brew"
		}
		if manager == "brew" || manager == "pdtm" {
			if e := c.requireComponent(manager); e != nil {
				return e
			}
		}
	}
	if c.cmd == "info" {
		if kind == "" {
			opts, err := systemMatches(name)
			if err != nil {
				return err
			}
			for _, opt := range opts {
				fmt.Println(title(opt.kind))
				if err = systemInfo(opt.kind, name); err != nil {
					return err
				}
			}
			if len(opts) > 0 {
				return nil
			}
		}
		switch kind {
		case "apt", "dnf", "pacman":
			return systemInfo(kind, name)
		case "pip":
			return c.python(name, saved.kind == "pip")
		case "pdtm":
			return c.pdtmInfo()
		default:
			opts, e := c.brewChoices(first(saved.ref, name), kind, saved)
			if e != nil {
				return e
			}
			if len(opts) == 0 {
				return usageError(tr("Homebrew package not found", "Пакет Homebrew не найден"))
			}
			return nil
		}
	}
	opt := choice{kind, name, ""}
	if !systemKind(kind) && kind != "pip" && kind != "pdtm" {
		opt, e = c.selectPackage(name, saved)
		if e != nil || opt.kind == "" {
			return e
		}
	}
	var args []string
	switch opt.kind {
	case "apt", "dnf", "pacman":
		if !localName.MatchString(name) || systemPath(opt.kind) == "" {
			return usageError(tr("Check the package name and installation of ", "Проверьте имя пакета и установку ") + opt.kind)
		}
		if kind != "" {
			names, err := systemNames(opt.kind, name, true)
			if err != nil {
				return err
			}
			if len(names) == 0 {
				return usageError(tr("Package not found · ", "Пакет не найден · ") + name)
			}
		}
		args = c.systemCommand(opt.kind, "install", name)
		fmt.Println(tr("Command ·", "Команда ·"), strings.Join(args, " "))
	case "pip":
		return c.python(name, saved.kind == "pip")
	case "pdtm":
		if !localName.MatchString(name) || binary("pdtm") == "" {
			return usageError(tr("Check the project name and PDTM installation", "Проверьте имя проекта и установку PDTM"))
		}
		fmt.Println(tr("Command ·", "Команда ·"), binary("pdtm"), "-i", name)
	default:
		fmt.Println(tr("Selected ·", "Выбрано ·"), title(opt.ref))
	}
	if e = c.approveInstall(); e != nil || c.dry {
		return e
	}
	row := []string{"INSERT OR REPLACE INTO packages VALUES(?,?)", name, opt.kind}
	if systemKind(opt.kind) {
		if e = runSystem(args, opt.kind, name, false, ""); e != nil {
			return e
		}
		return c.db.record(opt.kind+" install", name, row)
	}
	if opt.kind == "pdtm" {
		if e = execute("", binary("pdtm"), "-i", name); e != nil {
			return e
		}
		return c.db.record("pdtm install", name, row)
	}
	if e = execute("", binary("brew"), "install", "--"+opt.kind, opt.ref); e != nil {
		return e
	}
	return c.db.record("brew install", name, row, []string{"INSERT OR REPLACE INTO origins VALUES(?,?,?)", name, opt.ref, opt.origin})
}

func (c *cli) approveInstall() error {
	if c.dry {
		return nil
	}
	ok, e := c.confirm(tr("Install", "Установить"))
	if e != nil {
		return e
	}
	if !ok {
		return usageError(tr("Installation cancelled", "Установка отменена"))
	}
	return nil
}

func (c *cli) envPath(name string) (string, error) {
	if !pyName.MatchString(name) {
		return "", usageError(tr("Enter a PyPI project name", "Укажите имя проекта PyPI"))
	}
	dir := join(c.root, "venvs")
	env := join(dir, name)
	for _, p := range []string{dir, env} {
		if exists(p) {
			f, e := os.Lstat(p)
			if e != nil || !f.IsDir() {
				return "", usageError(tr("Unsafe environment path", "Небезопасный путь окружения"))
			}
		}
	}
	return env, nil
}

func (c *cli) python(name string, managed bool) error {
	if !managed {
		name = canonical(name)
		rows, e := c.db.query("SELECT name FROM apps WHERE name=? UNION SELECT name FROM packages WHERE name=?", name, name)
		if e != nil {
			return e
		}
		if len(rows) > 0 {
			return usageError(tr("Name already in use", "Имя уже занято"))
		}
	}
	env, e := c.envPath(name)
	if e != nil {
		return e
	}
	python := join(env, "bin/python")
	if c.cmd == "info" {
		if managed {
			return execute("", python, "-m", "pip", "show", name)
		}
		v, s, e := pypi(name)
		if e != nil {
			return e
		}
		if v == "" {
			return usageError(tr("PyPI project not found", "Нет такого проекта PyPI"))
		}
		fmt.Println(title(name), "[pip]", v, s)
		return nil
	}
	if managed || exists(env) {
		return usageError(tr("Environment already exists", "Окружение уже существует"))
	}
	fmt.Printf("https://pypi.org/project/%s/ → %s\n", name, env)
	if e = c.approveInstall(); e != nil || c.dry {
		return e
	}
	if e = c.requireComponent("pip"); e != nil {
		return e
	}
	if e = directory(filepath.Dir(env)); e != nil {
		return e
	}
	if e = os.Mkdir(env, 0700); e != nil {
		return e
	}
	var links []string
	done := false
	defer func() {
		if !done {
			for _, link := range links {
				os.Remove(link)
			}
			os.RemoveAll(env)
		}
	}()
	if e = execute("", pythonPath(), "-I", "-m", "venv", env); e != nil {
		return e
	}
	if e = execute(env, python, "-I", "-m", "pip", "--isolated", "install", "--index-url", "https://pypi.org/simple", name); e != nil {
		return e
	}
	names, e := pythonCommands(python, name)
	if e != nil {
		return e
	}
	changes := [][]string{{"INSERT INTO packages VALUES(?,'pip')", name}}
	for _, exe := range names {
		link := join(c.bin, exe)
		if e = os.Symlink(join(env, "bin", exe), link); e != nil {
			return e
		}
		links = append(links, link)
		changes = append(changes, []string{"INSERT INTO scripts VALUES(?,?)", name, exe})
	}
	if e = c.db.record("pip install", name, changes...); e != nil {
		return e
	}
	done = true
	fmt.Println(tr("Commands ·", "Команды ·"), first(strings.Join(names, ", "), tr("none, installed as a library", "нет, установлена библиотека")))
	return nil
}
