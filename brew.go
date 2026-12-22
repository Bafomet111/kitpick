package main

import (
	"encoding/json"
	"errors"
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
		return choice{}, "", usageError(tr("Invalid Homebrew data", "Ошибка данных Homebrew"))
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
		fmt.Println(tr("  Installed ·", "  Установлено ·"), first(b.versions(), tr("no", "нет")))
	}
	fmt.Println(tr("  Owner ·", "  Владелец ·"), first(owner, tr("unknown", "не определён")))
	if repo != "" {
		fmt.Println(tr("  Source code ·", "  Код ·"), repo)
	}
	if b.Homepage != "" && strings.TrimRight(b.Homepage, "/") != repo {
		fmt.Println(tr("  Website ·", "  Сайт ·"), clean(b.Homepage))
	}
	if b.Caveats != "" {
		fmt.Println(tr("  Note ·", "  Примечание ·"), strings.TrimSpace(b.Caveats))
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
				return nil, usageError(tr("Invalid Homebrew data for ", "Ошибка данных Homebrew для ") + m)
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
	var choices []choice
	var failures []error
	if strings.Contains(name, "/") && !automatic {
		var err error
		choices, err = c.brewChoices(name, kind, saved)
		if err != nil {
			return choice{}, err
		}
	} else if binary("brew") != "" || !automatic {
		for _, k := range brewKinds(kind) {
			opts, err := c.brewChoices(name, k, saved)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s · %w", k, err))
			}
			choices = append(choices, opts...)
		}
	}
	if automatic {
		opts, err := systemMatches(name)
		choices = append(choices, opts...)
		if err != nil {
			failures = append(failures, err)
		}
		if pyName.MatchString(name) {
			v, _, err := pypi(name)
			if err != nil {
				failures = append(failures, fmt.Errorf("PyPI · %w", err))
			}
			if v != "" {
				choices = append(choices, choice{"pip", name, ""})
			}
		}
		if binary("pdtm") != "" {
			names, err := pdtmCatalog()
			if err != nil {
				failures = append(failures, err)
			}
			if slices.Contains(names, name) {
				choices = append(choices, choice{"pdtm", name, ""})
			}
		}
	}
	var labels []string
	for _, v := range choices {
		labels = append(labels, details(v.kind, v.ref, v.origin)+"\n   → kitpick install --"+v.kind+" "+v.ref)
	}
	if len(labels) > 0 && (automatic || len(labels) > 1) {
		fmt.Println(tr("Installation sources", "Источники установки"))
	}
	if len(failures) > 0 || (automatic && len(labels) == 1) {
		for i, label := range labels {
			fmt.Printf("%d. %s\n", i+1, label)
		}
	}
	if len(failures) > 0 {
		return choice{}, usageError(tr("Incomplete search · ", "Поиск неполный · ") + errors.Join(failures...).Error() + tr(". Specify a source explicitly", ". Укажите источник явно"))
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
				return nil, usageError(tr("Invalid Homebrew name", "Некорректное имя Homebrew"))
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
