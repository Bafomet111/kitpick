package main

import (
	"fmt"
	"os"
	"strings"
)

type panel int

const (
	packagesPanel panel = iota
	searchPanel
	updatesPanel
	historyPanel
	panelCount
)

type menuRow struct{ name, source, detail string }
type menuData struct {
	rows     []menuRow
	warnings []string
}

func (c cli) panelData(tab panel, query string) menuData {
	var data menuData
	if err := c.loadPanel(tab, query, &data); err != nil {
		data.warnings = append(data.warnings, err.Error())
	}
	return data
}

func (c cli) loadPanel(tab panel, query string, data *menuData) error {
	if tab == searchPanel {
		if query == "" {
			return nil
		}
		if strings.HasPrefix(query, "-") {
			return usageError(tr("Enter a search query", "Укажите поисковый запрос"))
		}
		c.item = query
		kinds, groups, errs := c.searchSources()
		for i, err := range errs {
			if err != nil {
				data.warnings = append(data.warnings, fmt.Sprint(kinds[i], " · ", err))
			}
		}
		for _, exact := range []bool{true, false} {
			for i, group := range groups {
				for _, r := range group {
					if strings.EqualFold(r.name, query) != exact {
						continue
					}
					detail := r.label
					if r.installed {
						detail += tr(" · installed", " · установлено")
					}
					if r.summary != "" {
						detail += " · " + r.summary
					}
					data.rows = append(data.rows, menuRow{r.name, kinds[i], detail})
				}
			}
		}
		return nil
	}
	path := join(c.root, "state.db")
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return usageError(tr("Unsafe database path", "Небезопасный путь базы данных"))
	}
	db, err := connectDB(path, true)
	if err != nil {
		return err
	}
	defer db.close()
	c.db = db
	if tab == historyPanel {
		events, err := db.query("SELECT name,action,time FROM events ORDER BY rowid DESC")
		if err != nil {
			return err
		}
		for _, r := range events {
			data.rows = append(data.rows, menuRow{r[0], r[1], r[2]})
		}
		return nil
	}
	items, err := c.inventory()
	if err != nil {
		return err
	}
	brewOutdated := cachedBrewOutdated()
	for _, p := range items {
		detail := p.ref
		if tab == updatesPanel {
			detail, err = c.available(p, brewOutdated)
			if err != nil {
				data.warnings = append(data.warnings, fmt.Sprint(p.name, " · ", err))
				continue
			}
			if detail == "" {
				continue
			}
		}
		data.rows = append(data.rows, menuRow{p.name, p.kind, detail})
	}
	return nil
}

func (r menuRow) action(tab panel, key string) []string {
	if tab == historyPanel {
		return nil
	}
	if tab == searchPanel {
		switch key {
		case "i":
			return []string{"install", "--" + r.source, "--", r.name}
		case "enter":
			return []string{"info", "--" + r.source, "--", r.name}
		}
		return nil
	}
	switch key {
	case "enter":
		return []string{"info", "--", r.name}
	case "u":
		return []string{"update", "--", r.name}
	case "d":
		if tab == packagesPanel {
			source := r.source
			if source == "auto" {
				source = "brew"
			}
			return []string{"remove", "--" + source, "--", r.name}
		}
	}
	return nil
}
