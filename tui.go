package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type menu struct {
	cli                   cli
	tab                   panel
	width, height, cursor int
	query, input, filter  string
	editing, loading      bool
	generation            int
	data                  menuData
	visible               []menuRow
	args                  []string
}
type loadedPanel struct {
	generation int
	data       menuData
}

func newMenu(c cli) *menu {
	query := c.item
	c.item = "" // Keep a search query out of registry lookups on other tabs.
	return &menu{cli: c, tab: c.tab, query: query, input: query, editing: c.tab == searchPanel && query == ""}
}

// Restore the normal terminal before handing control to an interactive CLI command.
func (c *cli) tui() error {
	if !c.interactive || !terminal(os.Stdout) {
		return usageError(tr("kitpick tui requires an interactive terminal", "Для kitpick tui нужен интерактивный терминал"))
	}
	m := newMenu(*c)
	for {
		if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
			return err
		}
		if len(m.args) == 0 {
			return nil
		}
		args := m.args
		m.args = nil
		fmt.Println(title("kitpick " + clean(strings.Join(args, " "))))
		if err := run(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		fmt.Print(tr("\nEnter · return to kitpick ", "\nEnter · вернуться в kitpick "))
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
			return nil
		}
	}
}

func (m *menu) Init() tea.Cmd { return m.reload() }
func (m *menu) reload() tea.Cmd {
	m.generation++
	m.loading = true
	m.visible = nil
	m.data = menuData{}
	id, c, tab, q := m.generation, m.cli, m.tab, m.query
	return func() tea.Msg { return loadedPanel{id, c.panelData(tab, q)} }
}

func (m *menu) applyFilter() {
	m.visible = nil
	for _, row := range m.data.rows {
		if m.filter == "" || matches(row.name+" "+row.source, m.filter) {
			m.visible = append(m.visible, row)
		}
	}
	m.cursor = max(0, min(m.cursor, len(m.visible)-1))
}

func (m *menu) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch event := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = event.Width, event.Height
	case loadedPanel:
		if event.generation == m.generation {
			m.data = event.data
			m.loading = false
			m.applyFilter()
		}
	case tea.KeyMsg:
		key := event.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.editing && key != "tab" && key != "shift+tab" && key != "left" && key != "right" {
			switch key {
			case "esc":
				m.editing = false
			case "enter":
				m.editing = false
				m.cursor = 0
				if m.tab == searchPanel {
					m.query = strings.TrimSpace(m.input)
					return m, m.reload()
				}
				m.filter = m.input
				m.applyFilter()
			case "backspace", "ctrl+h":
				if r := []rune(m.input); len(r) > 0 {
					m.input = string(r[:len(r)-1])
				}
			case "ctrl+u":
				m.input = ""
			default:
				if event.Type == tea.KeyRunes || event.Type == tea.KeySpace {
					m.input += string(event.Runes)
				}
			}
			return m, nil
		}
		switch key {
		case "q":
			return m, tea.Quit
		case "tab", "right", "shift+tab", "left":
			step := 1
			if key == "left" || key == "shift+tab" {
				step = -1
			}
			m.tab = panel((int(m.tab) + step + int(panelCount)) % int(panelCount))
			m.cursor, m.filter = 0, ""
			m.editing = m.tab == searchPanel && m.query == ""
			m.input = ""
			return m, m.reload()
		case "/":
			m.editing = true
			m.input = m.filter
			if m.tab == searchPanel {
				m.input = m.query
			}
		case "esc":
			m.filter = ""
			m.applyFilter()
		case "r":
			return m, m.reload()
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = max(0, min(len(m.visible)-1, m.cursor+1))
		case "pgdown":
			m.cursor = max(0, min(len(m.visible)-1, m.cursor+m.pageSize()))
		case "pgup":
			m.cursor = max(0, m.cursor-m.pageSize())
		case "D":
			m.args = []string{"doctor"}
		case "S":
			m.args = []string{"setup"}
		default:
			if len(m.visible) > 0 {
				m.args = m.visible[m.cursor].action(m.tab, key)
			}
		}
		if len(m.args) > 0 {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *menu) pageSize() int { return max(1, m.height-10) }

func (m *menu) View() string {
	if m.width < 38 || m.height < 12 {
		return ansi.Truncate(tr("Enlarge window · q quit", "Увеличьте окно · q выход"), m.width, "")
	}
	accent := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("44"))
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	selected := lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("30")).Foreground(lipgloss.Color("231"))
	width := m.width - 2
	var lines []string
	line := func(s string) { lines = append(lines, " "+ansi.Truncate(s, width, "…")) }
	line(accent.Render("◆ kitpick") + "  " + muted.Render(displayVersion()+" · "+platform))
	panels := [panelCount]string{tr("Packages", "Пакеты"), tr("Search", "Поиск"), tr("Updates", "Обновления"), tr("History", "История")}
	tabs := make([]string, len(panels))
	for i, name := range panels {
		if i == int(m.tab) {
			tabs[i] = accent.Render("[" + name + "]")
		} else {
			tabs[i] = name
		}
	}
	line(strings.Join(tabs, " "))
	label, query := tr("Filter", "Фильтр"), m.filter
	if m.tab == searchPanel {
		label, query = tr("Search", "Поиск"), m.query
	}
	if m.editing {
		query = m.input + "▏"
	} else if query == "" {
		query = "/"
	}
	line(label + "  " + clean(query))
	nameWidth := min(32, width/3)
	sourceWidth := min(14, width/4)
	columns := func(a, b, c string) string {
		pad := func(s string, w int) string {
			s = ansi.Truncate(clean(s), w, "…")
			return s + strings.Repeat(" ", w-ansi.StringWidth(s))
		}
		return pad(a, nameWidth) + " " + pad(b, sourceWidth) + " " + clean(c)
	}
	source := tr("Source", "Источник")
	if m.tab == historyPanel {
		source = tr("Action", "Действие")
	}
	line(muted.Render("  " + columns(tr("Name", "Название"), source, tr("Details", "Подробности"))))
	size := m.pageSize()
	start := max(0, min(m.cursor-size/2, len(m.visible)-size))
	for i := start; i < min(start+size, len(m.visible)); i++ {
		row := m.visible[i]
		s := columns(row.name, row.source, row.detail)
		if i == m.cursor {
			line(selected.Render("› " + ansi.Truncate(s, width-2, "…")))
		} else {
			line("  " + s)
		}
	}
	if len(m.visible) == 0 {
		msg := tr("No matches found", "Ничего не найдено")
		switch {
		case m.loading:
			msg = tr("Loading…", "Загрузка…")
		case len(m.data.warnings) > 0:
			msg = tr("No data from available sources", "Нет данных из доступных источников")
		case m.filter != "":
		case m.tab == packagesPanel:
			msg = tr("Registry empty · Tab to search for packages", "Реестр пуст · Tab для поиска пакетов")
		case m.tab == searchPanel && m.query == "":
			msg = tr("Enter a name and press Enter", "Введите название и нажмите Enter")
		case m.tab == updatesPanel:
			msg = tr("No updates available", "Нет доступных обновлений")
		case m.tab == historyPanel:
			msg = tr("History is empty", "История пуста")
		}
		line(msg)
	}
	for len(lines) < size+4 {
		line("")
	}
	pos := 0
	detail := ""
	if len(m.visible) > 0 {
		pos = m.cursor + 1
		detail = clean(m.visible[m.cursor].detail)
	}
	line(muted.Render(fmt.Sprintf("%d/%d   %s", pos, len(m.visible), detail)))
	if len(m.data.warnings) > 0 {
		line(fmt.Sprintf("⚠ %d · %s", len(m.data.warnings), clean(m.data.warnings[0])))
	} else {
		line(muted.Render(strings.Repeat("─", width)))
	}
	actions := [panelCount]string{
		tr("Enter info · u update · d remove", "Enter инфо · u обновить · d удалить"),
		tr("Enter info · i install", "Enter инфо · i установить"),
		tr("Enter info · u update", "Enter инфо · u обновить"),
		tr("Latest actions first", "Сначала последние операции"),
	}
	if m.editing {
		line(accent.Render(tr("Enter apply · Esc cancel", "Enter применить · Esc отменить")))
		line(tr("Tab switch tabs · Ctrl+U clear · Ctrl+C quit", "Tab вкладки · Ctrl+U очистить · Ctrl+C выход"))
	} else {
		line(accent.Render(actions[m.tab]))
		line(tr("Tab switch tabs · ↑↓ select · / edit · q quit", "Tab вкладки · ↑↓ выбор · / ввод · q выход"))
		line(tr("r refresh · D doctor · S setup", "r перечитать · D диагностика · S настройка"))
	}
	return strings.Join(lines, "\n")
}
