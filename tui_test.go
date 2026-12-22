package main

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestMenuNavigation(t *testing.T) {
	home := setup(t)
	m := &menu{cli: cli{root: join(home, ".kitpick")}, width: 60, height: 14}
	m.Update(m.Init()())
	if !strings.Contains(m.View(), "Registry empty") || exists(m.cli.root) {
		t.Fatal(m.View())
	}
	_, pending := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !m.editing || m.tab != searchPanel {
		t.Fatal("search input")
	}
	_, updates := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m.Update(updates())
	m.Update(pending())
	if m.tab != updatesPanel || m.editing || m.loading || !strings.Contains(m.View(), "No updates available") {
		t.Fatal(m.View())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRight})
	if m.tab != historyPanel {
		t.Fatal(m.tab)
	}
}

func TestMenuRegistry(t *testing.T) {
	home := setup(t)
	path := join(home, "demo")
	write(t, path, "old")
	call(t, "install", path, "--yes")
	root := join(home, ".kitpick")
	m := &menu{cli: cli{root: root, bin: join(root, "bin")}, width: 50, height: 12}
	m.Update(m.Init()())
	if len(m.visible) != 1 || m.visible[0].name != "demo" {
		t.Fatal(m.data)
	}
	for _, key := range []string{"/", "xyz"} {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.visible) != 0 {
		t.Fatal(m.visible)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if !slices.Equal(m.args, []string{"remove", "--local", "--", "demo"}) {
		t.Fatal(m.args)
	}
	write(t, path, "new")
	for _, tab := range []panel{updatesPanel, historyPanel} {
		data := m.cli.panelData(tab, "")
		if len(data.rows) != 1 || data.rows[0].name != "demo" {
			t.Fatal(tab, data)
		}
	}
}

func TestMenuSearchActions(t *testing.T) {
	setup(t)
	c := cli{options: options{source: "brew"}}
	data := c.panelData(searchPanel, "firefox")
	if len(data.rows) == 0 || data.rows[0].source != "cask" {
		t.Fatal(data)
	}
	for key, cmd := range map[string]string{"i": "install", "enter": "info"} {
		args := data.rows[0].action(searchPanel, key)
		o, err := parse(args)
		check(t, err)
		if o.cmd != cmd || o.source != "cask" || o.item != "firefox" || o.yes {
			t.Fatal(o)
		}
	}
}

func TestMenuViewport(t *testing.T) {
	m := &menu{width: 42, height: 12}
	for i := 0; i < 20; i++ {
		m.visible = append(m.visible, menuRow{"包", "local", "\x1b[2J\n" + strings.Repeat("x", 100)})
	}
	m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if m.cursor != m.pageSize() {
		t.Fatal(m.cursor)
	}
	view := m.View()
	if strings.Contains(view, "\x1b[2J") || strings.Count(view, "\n") >= m.height {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > m.width {
			t.Fatal(line)
		}
	}
}

func TestMenuLaunch(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"tui", "--help"}} {
		o, err := parse(args)
		check(t, err)
		if o.cmd != "help" {
			t.Fatal(args, o)
		}
	}
	for _, tc := range []struct {
		args  string
		tab   panel
		query string
		edit  bool
	}{
		{"tui", packagesPanel, "", false},
		{"tui search", searchPanel, "", true},
		{"tui search redis", searchPanel, "redis", false},
		{"tui updates", updatesPanel, "", false},
		{"tui history", historyPanel, "", false},
	} {
		o, err := parse(strings.Fields(tc.args))
		check(t, err)
		m := newMenu(cli{options: o})
		if o.cmd != "tui" || m.tab != tc.tab || m.query != tc.query || m.editing != tc.edit || m.cli.item != "" {
			t.Fatal(tc.args, m)
		}
	}
	for _, args := range [][]string{{"tui", "other"}, {"tui", "history", "extra"}, {"tui", "updates", "extra"}, {"tui", "search", " "}, {"tui", "search", "a", "b"}} {
		if _, err := parse(args); err == nil {
			t.Fatal(args)
		}
	}
}
