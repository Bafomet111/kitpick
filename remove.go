package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type target struct {
	kind, name, ref, detail, hash string
	registered                    bool
}

func (t target) label() string {
	k := t.kind
	if k == "formula" || k == "cask" || k == "auto" {
		k = "Homebrew/" + k
	}
	scope := tr("external installation", "внешняя установка")
	if t.registered {
		scope = tr("kitpick registry", "реестр kitpick")
	}
	return details(t.name+" ["+k+"]", scope, t.detail)
}

func (c *cli) scripts(name string) ([]string, error) {
	rows, e := c.db.query("SELECT executable FROM scripts WHERE project=? ORDER BY executable", name)
	if e != nil {
		return nil, e
	}
	var scripts []string
	for _, r := range rows {
		if !scriptName.MatchString(r[0]) {
			return nil, usageError(tr("Invalid command name", "Недопустимое имя команды"))
		}
		scripts = append(scripts, r[0])
	}
	return scripts, nil
}

func (c *cli) targets() ([]target, error) {
	q, s := c.item, c.source
	if !valid.MatchString(q) {
		return nil, usageError(tr("Invalid program name", "Недопустимое имя программы"))
	}
	var found []target
	if (s == "" || s == "local") && localName.MatchString(q) {
		rows, e := c.db.query("SELECT source,hash FROM apps WHERE name=?", q)
		if e != nil {
			return nil, e
		}
		for _, r := range rows {
			p := join(c.bin, q)
			found = append(found, target{"local", q, q, details(p+" ← "+r[0], status(p, r[1]).String()), r[1], true})
		}
	}
	pkgs, e := c.db.query(packagesSQL + " ORDER BY name")
	if e != nil {
		return nil, e
	}
	known := false
	registered := ""
	for _, r := range pkgs {
		name, k := r[0], r[1]
		if systemKind(k) && name == q {
			registered = k
		}
		if k == "pdtm" && name == q {
			known = true
		}
		if k != "pip" || s != "" && s != "pip" {
			continue
		}
		scripts, e := c.scripts(name)
		if e != nil {
			return nil, e
		}
		if canonical(q) != canonical(name) && !slices.Contains(scripts, q) {
			continue
		}
		env, e := c.envPath(name)
		if e != nil {
			return nil, e
		}
		detail := tr("entire environment · ", "окружение целиком · ") + env
		if len(scripts) > 0 {
			detail += tr(" · commands ", " · команды ") + strings.Join(scripts, ", ")
		}
		found = append(found, target{"pip", name, name, detail, "", true})
	}
	if systemKind(s) || s == "" && registered != "" {
		k := first(s, registered)
		if !localName.MatchString(q) {
			return nil, usageError(tr("Invalid package name", "Недопустимое имя пакета"))
		}
		pkgs, err := installedSystem(k)
		if err != nil {
			return nil, err
		}
		if pkgs[q] != "" {
			found = append(found, target{k, q, q, pkgs[q], "", registered == k})
		} else if registered == k {
			found = append(found, target{k, q, "", tr("package missing · unregister only", "пакет отсутствует · только снятие с учёта"), "", true})
		}
	}
	if (s == "" || s == "pdtm") && (binary("pdtm") != "" || known || s == "pdtm") {
		dir, names, e := pdtmFiles()
		if e != nil {
			return nil, fmt.Errorf(tr("Could not check PDTM. Specify the source · %w", "Не удалось проверить PDTM. Уточните источник · %w"), e)
		} else if slices.Contains(names, q) {
			found = append(found, target{"pdtm", q, q, join(dir, q), "", known})
		} else if known && !exists(join(dir, q)) {
			found = append(found, target{"pdtm", q, "", tr("file missing · unregister only", "файл отсутствует · только снятие с учёта"), "", true})
		}
	}
	if s != "" && s != "formula" && s != "cask" && s != "brew" {
		return found, nil
	}
	if binary("brew") == "" && s == "" && !slices.ContainsFunc(pkgs, func(r []string) bool { return r[1] == "formula" || r[1] == "cask" || r[1] == "auto" }) {
		return found, nil
	}
	external, e := installedBrew(q, s)
	if e != nil {
		return nil, fmt.Errorf(tr("Could not check Homebrew. Specify the source · %w", "Не удалось проверить Homebrew. Уточните источник · %w"), e)
	}
	for _, r := range pkgs {
		name, k, ref := r[0], r[1], first(r[2], r[0])
		if k != "auto" && !slices.Contains(brewKinds(s), k) {
			continue
		}
		if !valid.MatchString(ref) || !valid.MatchString(name) {
			return nil, usageError(tr("Invalid Homebrew entry", "Недопустимая запись Homebrew"))
		}
		if k == "auto" && (s == "formula" || s == "cask") {
			k = s
		}
		var match string
		for i, p := range external {
			prefix := "homebrew/core/"
			if p.kind == "cask" {
				prefix = "homebrew/cask/"
			}
			if (k == "auto" || k == p.kind) && (ref == p.ref || ref == p.name || ref == prefix+p.name) {
				match = p.detail
				k = p.kind
				external = slices.Delete(external, i, i+1)
				break
			}
		}
		if name == q || ref == q || match != "" {
			found = append(found, target{k, name, ref, details(ref, r[3], match), "", true})
		}
	}
	return append(found, external...), nil
}

func (c *cli) remove() error {
	choices, e := c.targets()
	if e != nil {
		return e
	}
	if len(choices) == 0 {
		if path, e := exec.LookPath(c.item); e == nil {
			fmt.Println(tr("File found, installation source unverified ·", "Файл найден, но источник установки не подтверждён ·"), path)
		}
		return usageError(tr("Installed package not found in the selected sources", "Установленный пакет не найден в выбранных источниках"))
	}
	var labels []string
	for _, p := range choices {
		labels = append(labels, p.label())
	}
	i, e := c.choose(labels)
	if e != nil || i < 0 {
		return e
	}
	p := choices[i]
	fmt.Println(tr("To remove ·", "К удалению ·"), p.label())
	if p.name != c.item {
		fmt.Printf(tr("Your query “%s” matches package “%s”. The entire package will be removed.\n", "Запрос «%s» соответствует пакету «%s». Он будет удалён целиком.\n"), c.item, p.name)
	}
	var args []string
	switch p.kind {
	case "apt", "dnf", "pacman":
		if p.ref != "" {
			args = c.systemCommand(p.kind, "remove", p.name)
			fmt.Println(tr("Command ·", "Команда ·"), strings.Join(args, " "))
		}
	case "local":
		path := join(c.bin, p.name)
		state := status(path, p.hash)
		switch state {
		case fileOK, fileNotExecutable:
			fmt.Println(tr("Remove file", "Удаление файла"), path)
		case fileMissing:
			fmt.Println(tr("Unregister", "Снятие с учёта"), path)
		default:
			return usageError(tr("Cannot remove · ", "Удаление запрещено · ") + state.String())
		}
	case "pip":
	case "pdtm":
		if p.ref == "" {
			break
		}
		args = []string{"-r", p.name}
		fmt.Println(tr("Command · pdtm -r", "Команда · pdtm -r"), p.name)
	default:
		args = []string{"uninstall"}
		if p.kind != "auto" {
			args = append(args, "--"+p.kind)
		}
		args = append(args, p.ref)
		fmt.Println(tr("Command · brew", "Команда · brew"), strings.Join(args, " "))
	}
	if c.dry {
		return nil
	}
	ok, e := c.confirm(tr("Remove ", "Удалить ") + p.name)
	if e != nil {
		return e
	}
	if !ok {
		fmt.Println(tr("Removal cancelled", "Удаление отменено"))
		return nil
	}
	lock, e := c.lock(p.name)
	if e != nil {
		return e
	}
	defer lock.Close()
	current, e := c.targets()
	if e != nil {
		return e
	}
	if !slices.Contains(current, p) {
		return usageError(tr("Installation details changed. Run the command again", "Сведения об установке изменились. Повторите команду"))
	}
	var paths []string
	switch p.kind {
	case "local":
		path := join(c.bin, p.name)
		if exists(path) {
			paths = append(paths, path)
		}
		e = c.stage(paths, func() error { return c.db.record("remove", p.name, []string{"DELETE FROM apps WHERE name=?", p.name}) })
		if e == nil {
			if len(paths) == 0 {
				fmt.Println(tr("Registry entry removed", "Регистрация удалена"), path)
			} else {
				fmt.Println(tr("Removed", "Удалено"), path)
			}
		}
		return e
	case "pip":
		env, e := c.envPath(p.name)
		if e != nil {
			return e
		}
		scripts, e := c.scripts(p.name)
		if e != nil {
			return e
		}
		for _, exe := range scripts {
			link := join(c.bin, exe)
			if dest, e := os.Readlink(link); e == nil && dest == join(env, "bin", exe) {
				paths = append(paths, link)
			}
		}
		if exists(env) {
			paths = append(paths, env)
		}
		return c.stage(paths, func() error {
			return c.db.record("pip remove", p.name, []string{"DELETE FROM scripts WHERE project=?", p.name}, []string{"DELETE FROM packages WHERE name=?", p.name})
		})
	}
	if systemKind(p.kind) {
		action := " unregister"
		if p.ref != "" {
			if e = runSystem(args, p.kind, p.name, true, ""); e != nil {
				return e
			}
			action = " remove"
		}
		return c.db.record(p.kind+action, p.name, []string{"DELETE FROM packages WHERE name=? AND kind=?", p.name, p.kind})
	}
	if p.kind == "pdtm" && p.ref == "" {
		return c.db.record("pdtm unregister", p.name, []string{"DELETE FROM packages WHERE name=? AND kind='pdtm'", p.name})
	}
	manager := "brew"
	if p.kind == "pdtm" {
		manager = "pdtm"
	}
	if e = execute("", binary(manager), args...); e != nil {
		return e
	}
	var changes [][]string
	if p.registered {
		changes = [][]string{{"DELETE FROM origins WHERE name=?", p.name}, {"DELETE FROM packages WHERE name=?", p.name}}
	}
	return c.db.record(manager+" remove", p.name, changes...)
}

// Rename within the same filesystem so a failed registry transaction can be undone.
func (c *cli) stage(paths []string, commit func() error) (err error) {
	dir, e := os.MkdirTemp(c.root, ".remove-")
	if e != nil {
		return e
	}
	var backups []string
	defer func() {
		if err != nil {
			for i := len(backups) - 1; i >= 0; i-- {
				if exists(paths[i]) || os.Rename(backups[i], paths[i]) != nil {
					err = fmt.Errorf(tr("%w · backup saved to %s", "%w · резервная копия сохранена в %s"), err, dir)
					return
				}
			}
		}
		if e := os.RemoveAll(dir); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	}()
	for i, path := range paths {
		backup := join(dir, fmt.Sprint(i))
		if err = os.Rename(path, backup); err != nil {
			return err
		}
		backups = append(backups, backup)
	}
	return commit()
}
