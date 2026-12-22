package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

func binary(name string) string {
	paths := []string{name}
	if name == "brew" {
		paths = append(paths, "/opt/homebrew/bin/brew", "/usr/local/bin/brew", "/home/linuxbrew/.linuxbrew/bin/brew")
	} else {
		paths = append(paths, join(os.Getenv("HOME"), "go/bin/pdtm"))
	}
	for _, p := range paths {
		if path, e := exec.LookPath(p); e == nil {
			return path
		}
	}
	return ""
}

func execute(dir, bin string, args ...string) error {
	if bin == "" {
		return usageError(tr("Package manager not found", "Менеджер пакетов не найден"))
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func brew(args ...string) (string, error) {
	path := binary("brew")
	if path == "" {
		return "", usageError(tr("Homebrew not found", "Homebrew не найден"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = time.Second
	out, e := cmd.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("Homebrew · %w", ctx.Err())
	}
	if err, ok := e.(*exec.ExitError); ok {
		msg := strings.TrimSpace(string(err.Stderr))
		if args[0] == "search" && err.ExitCode() == 1 && strings.Contains(msg, "No formulae or casks found") {
			return "", nil
		}
		if msg != "" {
			return "", fmt.Errorf("Homebrew · %s", msg)
		}
	}
	return string(out), e
}

func pdtm(home string, args ...string) (string, error) {
	bin := binary("pdtm")
	if bin == "" {
		return "", usageError(tr("PDTM not found in PATH or ~/go/bin", "PDTM не найден в PATH или ~/go/bin"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	if home != "" {
		cmd.Env = append(os.Environ(), "HOME="+home)
	}
	out, e := cmd.CombinedOutput()
	s := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(string(out), "")
	if e != nil {
		return "", fmt.Errorf("PDTM · %w %s", e, strings.TrimSpace(s))
	}
	return s, nil
}

func pdtmFiles() (string, []string, error) {
	raw, e := pdtm("", "-sp")
	if e != nil {
		return "", nil, e
	}
	paths := regexp.MustCompile(`(?m)^(?:\[INF\][ \t]*Path:[ \t]*)?(/[^/\s][^\n]*)$`).FindAllStringSubmatch(raw, -1)
	if len(paths) != 1 {
		return "", nil, usageError(tr("Could not locate the PDTM directory", "Не удалось определить каталог PDTM"))
	}
	dir := strings.TrimSpace(paths[0][1])
	files, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return dir, nil, nil
	}
	if e != nil {
		return "", nil, e
	}
	var names []string
	for _, f := range files {
		if executable(join(dir, f.Name())) {
			names = append(names, f.Name())
		}
	}
	return dir, names, nil
}

func (c *cli) pdtmInfo() error {
	if c.cmd == "pdtm" {
		raw, e := pdtm("", "-version")
		if e != nil {
			return e
		}
		v := regexp.MustCompile(`\bv?\d+(?:\.\d+)*(?:[-+][\w.-]+)?\b`).FindString(raw)
		if v == "" {
			v = tr("unknown version", "версия неизвестна")
		}
		fmt.Println(title("PDTM"), v, binary("pdtm"))
	}
	dir, names, e := pdtmFiles()
	if e != nil {
		return e
	}
	fmt.Println(title(tr("PDTM directory", "Каталог PDTM")), dir)
	if !exists(dir) {
		fmt.Println(tr("Directory has not been created yet", "Каталог ещё не создан"))
		if c.cmd == "list" {
			return nil
		}
	}
	switch c.cmd {
	case "pdtm":
		fmt.Println(tr("Executables ·", "Исполняемых файлов ·"), len(names))
	case "info":
		if !slices.Contains(names, c.item) {
			return usageError(tr("File not found in the PDTM directory", "Файл не найден в каталоге PDTM"))
		}
		path := join(dir, c.item)
		sum, e := digest(path)
		if e != nil {
			return e
		}
		fmt.Printf(tr("%s [pdtm]\nPath · %s\nSHA256 · %s\n", "%s [pdtm]\nПуть · %s\nSHA256 · %s\n"), title(c.item), path, sum)
	default:
		count := 0
		for _, name := range names {
			if matches(name, c.item) {
				fmt.Println(name)
				count++
			}
		}
		if count == 0 {
			if c.item == "" {
				fmt.Println(tr("No executables", "Нет исполняемых файлов"))
			} else {
				fmt.Println(tr("No matches found", "Ничего не найдено"))
			}
		}
	}
	return nil
}

func pdtmCatalog() ([]string, error) {
	// PDTM may edit shell profiles and probe existing executables during catalog lookup.
	home, e := os.MkdirTemp("", "kitpick-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(home)
	raw, e := pdtm(home, "-duc", "-nc", "-bp", join(home, "bin"))
	if e != nil {
		return nil, e
	}
	entries := regexp.MustCompile(`(?m)^[ \t]*\d+\.[ \t]+([\w.+-]+)[ \t]+\(([^)\n]+)\)`).FindAllStringSubmatch(raw, -1)
	if len(entries) == 0 {
		return nil, errors.New(tr("could not read the PDTM list", "не удалось прочитать список PDTM"))
	}
	var names []string
	for _, m := range entries {
		if m[2] != "not supported" && localName.MatchString(m[1]) {
			names = append(names, m[1])
		}
	}
	return names, nil
}

var client = &http.Client{Timeout: 4 * time.Second}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, strings.Join(strings.Fields(s), " "))
}

func pypi(name string) (string, string, error) {
	res, e := client.Get("https://pypi.org/pypi/" + name + "/json")
	if e != nil {
		return "", "", e
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return "", "", nil
	}
	if res.StatusCode != 200 {
		return "", "", fmt.Errorf("PyPI · %s", res.Status)
	}
	var data struct {
		Info struct{ Version, Summary string }
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&data); e != nil {
		return "", "", e
	}
	if data.Info.Version == "" {
		return "", "", errors.New(tr("invalid PyPI response", "некорректный ответ PyPI"))
	}
	return clean(data.Info.Version), clean(data.Info.Summary), nil
}

type result struct {
	name, label, action, summary string
	installed                    bool
}

func (c *cli) lookup(kind string) ([]result, error) {
	q := c.item
	var rows []result
	switch kind {
	case "apt", "dnf", "pacman":
		names, e := systemNames(kind, q, false)
		if e != nil {
			return nil, e
		}
		installed, e := installedSystem(kind)
		if e != nil {
			return nil, e
		}
		for _, n := range names {
			rows = append(rows, result{n, kind, "kitpick install --" + kind, "", installed[n] != ""})
		}
		return rows, nil
	case "pip":
		if !pyName.MatchString(q) {
			if c.source == "pip" {
				return nil, usageError(tr("Enter the exact PyPI project name", "Укажите точное имя проекта PyPI"))
			}
			return nil, nil
		}
		v, s, e := pypi(q)
		if e != nil || v == "" {
			return nil, e
		}
		dir := join(c.root, "venvs")
		envs, _ := os.ReadDir(dir)
		installed := false
		for _, env := range envs {
			if canonical(env.Name()) == canonical(q) && exists(join(dir, env.Name(), "bin/python")) {
				installed = true
			}
		}
		return []result{{q, "pip " + v, "kitpick install --pip", s, installed}}, nil
	case "pdtm":
		if binary("pdtm") == "" && c.source == "" {
			return nil, nil
		}
		names, e := pdtmCatalog()
		if e != nil {
			return nil, e
		}
		var files []string
		for _, name := range names {
			if matches(name, q) {
				if len(rows) == 0 {
					_, files, e = pdtmFiles()
				}
				rows = append(rows, result{name, "pdtm", "pdtm -i", "", slices.Contains(files, name)})
			}
		}
		return rows, e
	default:
		raw, e := brew("search", "--"+kind, q)
		if e != nil || strings.TrimSpace(raw) == "" {
			return nil, e
		}
		list, e := brew("list", "--"+kind, "-1")
		installed := strings.Fields(list)
		seen := map[string]bool{}
		for _, name := range strings.Fields(raw) {
			if valid.MatchString(name) && !seen[name] {
				seen[name] = true
				rows = append(rows, result{name, "brew/" + kind, "kitpick install --" + kind, "", slices.Contains(installed, name)})
			}
		}
		return rows, e
	}
}

func (c *cli) search() error {
	c.item = strings.TrimSpace(c.item)
	if c.item == "" || strings.HasPrefix(c.item, "-") {
		return usageError(tr("Enter a search query", "Укажите поисковый запрос"))
	}
	kinds, rows, errs := c.searchSources()
	failed := false
	for i, e := range errs {
		if e != nil {
			if c.source != "" && len(kinds) == 1 {
				return e
			}
			failed = true
			fmt.Fprintln(os.Stderr, kinds[i], "·", e)
		}
	}
	total := 0
	for i, label := range []string{tr("Exact matches", "Точные совпадения"), tr("Other results", "Другие результаты")} {
		var group []result
		for _, r := range rows {
			for _, v := range r {
				if strings.EqualFold(v.name, c.item) == (i == 0) {
					group = append(group, v)
				}
			}
		}
		if len(group) == 0 {
			continue
		}
		total += len(group)
		fmt.Println(title(fmt.Sprintf("%s · %d", label, len(group))))
		for _, v := range group {
			marker := ""
			if v.installed {
				marker = tr(" · installed", " · установлено")
			}
			fmt.Printf("  %s  [%s]%s\n", title(v.name), v.label, marker)
			if v.summary != "" {
				fmt.Println("    " + v.summary)
			}
			fmt.Printf("    → %s %s\n\n", v.action, v.name)
		}
	}
	if total == 0 {
		if failed {
			fmt.Println(tr("No results from available sources", "Нет результатов в доступных источниках"))
		} else {
			fmt.Println(tr("No matches found", "Ничего не найдено"))
		}
	}
	return nil
}

func (c *cli) searchSources() ([]string, [][]result, []error) {
	kinds := []string{"formula", "cask", "pip", "pdtm"}
	if c.source == "brew" {
		kinds = kinds[:2]
	} else if c.source != "" {
		kinds = []string{c.source}
	} else {
		if binary("brew") == "" {
			kinds = kinds[2:]
		}
		kinds = append(kinds, systemSources()...)
	}
	// Fetch independently, then render in stable source order.
	rows := make([][]result, len(kinds))
	errs := make([]error, len(kinds))
	var wg sync.WaitGroup
	for i, k := range kinds {
		wg.Add(1)
		go func() { defer wg.Done(); rows[i], errs[i] = c.lookup(k) }()
	}
	wg.Wait()
	return kinds, rows, errs
}
