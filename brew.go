package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type brewItem struct {
	Name                                              json.RawMessage
	Token, Tap, Homepage, URL, Desc, Caveats, Version string
	FullName                                          string `json:"full_name"`
	FullToken                                         string `json:"full_token"`
	Aliases                                           []string
	Versions                                          struct{ Stable string }
	URLs                                              struct{ Stable struct{ URL string } }
	Installed                                         json.RawMessage
}
type brewData struct{ Formulae, Casks []brewItem }

func (b brewData) items(k string) []brewItem {
	if k == "cask" {
		return b.Casks
	}
	return b.Formulae
}

// Casks encode name as an array of display names and use token as their identifier.
func (b brewItem) identifier() string {
	if b.Token != "" {
		return b.Token
	}
	var name string
	json.Unmarshal(b.Name, &name)
	return name
}

func (b brewItem) versions() string {
	var s string
	if json.Unmarshal(b.Installed, &s) == nil {
		return s
	}
	var entries []struct{ Version string }
	json.Unmarshal(b.Installed, &entries)
	var versions []string
	for _, v := range entries {
		versions = append(versions, v.Version)
	}
	return strings.Join(versions, ", ")
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func details(values ...string) string {
	return strings.Join(slices.DeleteFunc(values, func(v string) bool { return v == "" }), " · ")
}

func brewInfo(args ...string) (brewData, error) {
	var data brewData
	raw, e := brew(append([]string{"info", "--json=v2"}, args...)...)
	if e != nil {
		return data, e
	}
	e = json.Unmarshal([]byte(raw), &data)
	return data, e
}

func brewKinds(source string) []string {
	if source == "formula" || source == "cask" {
		return []string{source}
	}
	return []string{"formula", "cask"}
}

type choice struct{ kind, ref, origin string }

var repository = regexp.MustCompile(`^https://(?:github\.com|gitlab\.com)/([\w.-]+)/[\w.-]+`)

func (b brewItem) card(k string) (choice, string, error) {
	name := b.identifier()
	ref := b.Tap + "/" + name
	if !valid.MatchString(ref) || strings.Count(ref, "/") != 2 || !scriptName.MatchString(name) {
		return choice{}, "", usageError("Ошибка данных Homebrew")
	}
	url := first(b.URL, b.URLs.Stable.URL)
	var repo, owner string
	for _, s := range []string{url, b.Homepage} {
		if m := repository.FindStringSubmatch(s); m != nil {
			repo = strings.TrimSuffix(m[0], ".git")
			owner = m[1]
			break
		}
	}
	fmt.Println(strings.TrimSpace(title(ref) + " [" + k + "] " + first(b.Versions.Stable, b.Version)))
	if b.Desc != "" {
		fmt.Println("  " + clean(b.Desc))
	}
	if b.Installed != nil {
		fmt.Println("  Установлено ·", first(b.versions(), "нет"))
	}
	fmt.Println("  Владелец ·", first(owner, "не определён"))
	if repo != "" {
		fmt.Println("  Код ·", repo)
	}
	if b.Homepage != "" && strings.TrimRight(b.Homepage, "/") != repo {
		fmt.Println("  Сайт ·", clean(b.Homepage))
	}
	if b.Caveats != "" {
		fmt.Println("  Примечание ·", strings.TrimSpace(b.Caveats))
	}
	return choice{k, ref, first(repo, b.Homepage, url)}, owner, nil
}

func (c *cli) brewChoices(name, kind string, saved choice) ([]choice, error) {
	direct := c.cmd == "info" || strings.Contains(name, "/")
	qualified := direct && len(brewKinds(kind)) == 2
	var data brewData
	var e error
	if qualified {
		data, e = brewInfo(name)
		if e != nil {
			return nil, e
		}
	}
	var result []choice
	for _, k := range brewKinds(kind) {
		matches := []string{name}
		if !direct {
			raw, e := brew("search", "--"+k, "/(^|/)"+regexp.QuoteMeta(name)+"$/")
			if e != nil {
				return nil, e
			}
			matches = strings.Fields(raw)
			slices.Sort(matches)
			matches = slices.Compact(matches)
		}
		for _, m := range matches {
			if !valid.MatchString(m) || filepath.Base(m) != filepath.Base(name) {
				continue
			}
			if !qualified {
				data, e = brewInfo("--"+k, m)
				if e != nil {
					return nil, e
				}
			}
			entries := data.items(k)
			if qualified && len(entries) == 0 {
				continue
			}
			if len(entries) != 1 {
				return nil, usageError("Ошибка данных Homebrew для " + m)
			}
			opt, owner, e := entries[0].card(k)
			if e != nil {
				return nil, e
			}
			if c.owner != "" && !strings.EqualFold(owner, c.owner) {
				continue
			}
			if c.cmd == "install" && saved.ref != "" && (opt.ref != saved.ref || opt.origin != saved.origin) {
				continue
			}
			if !slices.Contains(result, opt) {
				result = append(result, opt)
			}
		}
	}
	return result, nil
}

func (c *cli) selectPackage(name string, saved choice) (choice, error) {
	automatic := c.source == "" && c.owner == "" && saved.kind == ""
	kind := saved.kind
	if c.source == "cask" || c.source == "formula" {
		kind = c.source
	}
	choices, e := c.brewChoices(name, kind, saved)
	if automatic {
		if pyName.MatchString(name) {
			v, _, err := pypi(name)
			if err != nil {
				return choice{}, usageError("Поиск неполный · PyPI · " + err.Error() + ". Укажите источник явно")
			}
			if v != "" {
				choices = append(choices, choice{"pip", name, ""})
			}
		}
		if binary("pdtm") != "" {
			names, err := pdtmCatalog()
			if err != nil {
				return choice{}, usageError("Поиск неполный · " + err.Error() + ". Укажите источник явно")
			}
			if slices.Contains(names, name) {
				choices = append(choices, choice{"pdtm", name, ""})
			}
		}
	}
	if e != nil {
		return choice{}, usageError("Поиск неполный · " + e.Error() + ". Укажите источник явно")
	}
	var labels []string
	for _, v := range choices {
		labels = append(labels, details(v.kind, v.ref, v.origin))
	}
	i, e := c.choose(labels)
	if e != nil || i < 0 {
		return choice{}, e
	}
	return choices[i], nil
}

func installedBrew(query, source string) ([]target, error) {
	data, e := brewInfo("--installed")
	if e != nil {
		return nil, e
	}
	owner := ""
	if !strings.Contains(query, "/") && source != "cask" {
		if path, e := exec.LookPath(query); e == nil {
			raw, e := brew("--cellar")
			if e != nil {
				return nil, e
			}
			dir, e := filepath.EvalSymlinks(strings.TrimSpace(raw))
			real, err := filepath.EvalSymlinks(path)
			if e == nil && err == nil && filepath.IsAbs(dir) {
				rel, e := filepath.Rel(dir, real)
				parts := strings.Split(rel, "/")
				if e == nil && len(parts) >= 3 && parts[0] != ".." {
					owner = parts[0]
				}
			}
		}
	}
	var found []target
	for _, k := range brewKinds(source) {
		for _, b := range data.items(k) {
			name := b.identifier()
			ref := first(b.FullName, b.FullToken, name)
			qualified := b.Tap + "/" + name
			if query != name && query != ref && query != qualified && !slices.Contains(b.Aliases, query) && !(k == "formula" && name == owner && owner != "") {
				continue
			}
			if !valid.MatchString(ref) || !scriptName.MatchString(name) {
				return nil, usageError("Некорректное имя Homebrew")
			}
			detail := details(ref, b.versions(), clean(b.Desc))
			if query == qualified {
				ref = qualified
			}
			found = append(found, target{kind: k, name: name, ref: ref, detail: detail})
		}
	}
	return found, nil
}
