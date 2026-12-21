package main

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

const help = `kitpick · управление программами

  tui                                              Интерактивное меню с установленными пакетами
  tui search [ЗАПРОС]                              Открыть поиск в меню
  tui updates                                      Открыть доступные обновления
  tui history                                      Открыть историю операций
  version, --version                               Версия, платформа и дата сборки
  self-update [--dry-run] [--yes]                  Обновить сам kitpick из GitHub Releases
  setup [--brew|--pip|--pdtm|--full]               Проверить и установить компоненты
  install ИМЯ|ПУТЬ [--name ИМЯ] [--owner ВЛАДЕЛЕЦ]  Установить пакет или скопировать файл
  search ЗАПРОС [ИСТОЧНИК]                         Найти пакет (PyPI по точному имени)
  info ИМЯ                                         Сведения о пакете
  remove ИМЯ [--local]                             Найти источник и подтвердить удаление
  list [ФИЛЬТР] [ИСТОЧНИК]                         Показать установленные программы
  doctor                                           Проверить реестр, PATH и установки
  outdated [ИМЯ]                                   Показать доступные обновления
  update [ИМЯ] [--dry-run] [--yes]                 Обновить одну или все зарегистрированные программы
  discover                                         Исполняемые файлы в PATH
  history                                          История операций
  pdtm                                             Версия и каталог PDTM

Для search, install, info, remove и list доступны --brew, --pdtm, --apt, --dnf и --pacman.
Для search, install, info и remove также доступен --pip. Для install, info и remove — --formula и --cask.
Для удаления системного пакета вне реестра явно укажите менеджер.
Для setup, install, update, self-update и remove доступны --dry-run (план) и --yes (подтверждение).
`

type usageError string

func (e usageError) Error() string { return string(e) }

type options struct {
	tab                            panel
	cmd, item, source, name, owner string
	yes, dry                       bool
}

func parse(args []string) (options, error) {
	var o options
	if len(args) == 0 {
		return options{cmd: "help"}, nil
	}
	o.cmd = args[0]
	if o.cmd == "--help" || o.cmd == "-h" {
		o.cmd = "help"
		return o, nil
	}
	if o.cmd == "--version" {
		o.cmd = "version"
	}
	allowed, ok := map[string]string{"tui": "", "version": "", "self-update": "", "setup": "brew pip pdtm full", "list": "brew pdtm", "search": "brew pip pdtm", "info": "brew formula cask pip pdtm", "install": "brew formula cask pip pdtm", "remove": "brew formula cask pip pdtm local", "pdtm": "", "history": "", "discover": "", "doctor": "", "update": "", "outdated": ""}[o.cmd]
	if !ok {
		if o.cmd == "inatall" {
			return o, usageError("Неизвестная команда inatall. Возможно, вы имели в виду install.")
		}
		return o, usageError(help)
	}
	if allowed != "" && o.cmd != "setup" {
		allowed += " " + strings.Join(systemKinds, " ")
	}
	var items []string
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			items = append(items, args[i+1:]...)
			break
		}
		if a == "--help" || a == "-h" {
			o.cmd = "help"
			return o, nil
		}
		if !strings.HasPrefix(a, "-") {
			items = append(items, a)
			continue
		}
		flag, v, eq := strings.Cut(a, "=")
		if (flag == "--name" || flag == "--owner") && o.cmd == "install" {
			if !eq {
				i++
				if i >= len(args) || strings.HasPrefix(args[i], "-") {
					return o, usageError("Ожидается значение " + flag)
				}
				v = args[i]
			}
			if strings.TrimSpace(v) == "" {
				return o, usageError("Пустое значение " + flag)
			}
			if flag == "--name" {
				o.name = v
			} else {
				o.owner = v
			}
			continue
		}
		if !eq && (o.cmd == "setup" || o.cmd == "install" || o.cmd == "remove" || o.cmd == "update" || o.cmd == "self-update") {
			if a == "--yes" {
				o.yes = true
				continue
			}
			if a == "--dry-run" {
				o.dry = true
				continue
			}
		}
		s := strings.TrimPrefix(a, "--")
		if strings.HasPrefix(a, "--") && o.source == "" && slices.Contains(strings.Fields(allowed), s) {
			o.source = s
			continue
		}
		return o, usageError("Недопустимый параметр " + a)
	}
	if o.cmd == "tui" && len(items) > 0 {
		switch items[0] {
		case "search":
			o.tab = searchPanel
		case "updates":
			o.tab = updatesPanel
		case "history":
			o.tab = historyPanel
		default:
			return o, usageError("Доступные вкладки kitpick tui: search, updates, history")
		}
		if len(items) > 1 {
			if o.tab != searchPanel || len(items) != 2 {
				return o, usageError("Только tui search принимает один поисковый запрос")
			}
			o.item = strings.TrimSpace(items[1])
			if o.item == "" || strings.HasPrefix(o.item, "-") {
				return o, usageError("Укажите поисковый запрос")
			}
		}
		return o, nil
	}
	optional := o.cmd == "list" || o.cmd == "update" || o.cmd == "outdated"
	if o.cmd == "setup" {
		if len(items) > 0 {
			return o, usageError(help)
		}
		return o, nil
	}
	if len(items) > 1 || !optional && (len(items) == 1) != (allowed != "") {
		return o, usageError(help)
	}
	if len(items) > 0 {
		o.item = items[0]
		if o.item == "" {
			return o, usageError("Пустое имя")
		}
	}
	if o.name != "" && o.source != "" || o.owner != "" && (o.source == "pip" || o.source == "pdtm" || systemKind(o.source)) {
		return o, usageError("Несовместимые параметры")
	}
	return o, nil
}

var (
	join       = filepath.Join
	valid      = regexp.MustCompile(`^([\w][\w.+-]*/){0,2}[\w][\w.+@-]*$`)
	localName  = regexp.MustCompile(`^[\w][\w.+-]*$`)
	scriptName = regexp.MustCompile(`^[\w][\w.+@-]*$`)
	pyName     = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	separators = regexp.MustCompile("[-_.]+")
)

func canonical(s string) string { return separators.ReplaceAllString(strings.ToLower(s), "-") }

func title(s string) string {
	if _, off := os.LookupEnv("NO_COLOR"); !off && terminal(os.Stdout) {
		return "\033[1;36m" + s + "\033[0m"
	}
	return s
}

func matches(s, q string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(strings.TrimSpace(q)))
}

func exists(path string) bool { _, e := os.Lstat(path); return !os.IsNotExist(e) }

func executable(path string) bool {
	f, e := os.Stat(path)
	return e == nil && f.Mode().IsRegular() && syscall.Access(path, 1) == nil
}

func directory(path string) error {
	if e := os.Mkdir(path, 0700); e != nil && !os.IsExist(e) {
		return e
	}
	f, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if !f.IsDir() {
		return usageError("Небезопасный каталог " + path)
	}
	return nil
}

type cli struct {
	options
	root, bin   string
	db          *database
	input       *bufio.Reader
	interactive bool
}

func (c *cli) answer(prompt string) string {
	fmt.Print(prompt)
	s, e := c.input.ReadString('\n')
	if e != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(s))
}

func (c *cli) confirm(prompt string) (bool, error) {
	if c.yes {
		return true, nil
	}
	if !c.interactive {
		return false, usageError("Требуется подтверждение. В сценариях используйте --yes")
	}
	switch c.answer(prompt + "? [y/N] ") {
	case "да", "д", "yes", "y":
		return true, nil
	}
	return false, nil
}

func (c *cli) choose(labels []string) (int, error) {
	if len(labels) == 0 {
		return -1, usageError("Нет совпадений")
	}
	if len(labels) == 1 {
		return 0, nil
	}
	for i, s := range labels {
		fmt.Printf("%d. %s\n", i+1, s)
	}
	if c.dry {
		return -1, nil
	}
	if !c.interactive {
		return -1, usageError("Несколько совпадений. Уточните источник или имя пакета")
	}
	n, e := strconv.Atoi(c.answer("Номер пакета (Enter отменяет) · "))
	if e != nil || n < 1 || n > len(labels) {
		return -1, nil
	}
	return n - 1, nil
}

func (c *cli) lock(name string) (*os.File, error) {
	dir := join(c.root, "locks")
	if e := directory(dir); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(canonical(name))))), os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, usageError("Для этого имени уже выполняется операция")
	}
	return f, nil
}

func (c *cli) run() error {
	switch c.cmd {
	case "tui":
		return c.tui()
	case "self-update":
		return c.selfUpdate()
	case "setup":
		return c.setupComponents()
	case "help":
		fmt.Print(help)
		return nil
	case "search":
		return c.search()
	case "discover":
		seen := map[string]bool{}
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if seen[dir] {
				continue
			}
			seen[dir] = true
			abs, e := filepath.Abs(dir)
			if e != nil {
				continue
			}
			files, e := os.ReadDir(abs)
			if e != nil {
				fmt.Fprintln(os.Stderr, e)
				continue
			}
			for _, f := range files {
				p := join(abs, f.Name())
				if executable(p) {
					fmt.Println(p)
				}
			}
		}
		return nil
	case "pdtm":
		return c.pdtmInfo()
	case "info", "list":
		if systemKind(c.source) {
			if c.cmd == "list" {
				return systemList(c.source, c.item)
			}
			return systemInfo(c.source, c.item)
		}
		if c.source == "pdtm" {
			return c.pdtmInfo()
		}
		if c.cmd == "list" && c.source == "brew" {
			raw, e := brew("list", "--versions")
			if e != nil {
				return e
			}
			for _, line := range strings.Split(raw, "\n") {
				w := strings.Fields(line)
				if len(w) > 0 && matches(w[0], c.item) {
					w[0] = title(w[0])
					fmt.Println(strings.Join(w, " "))
				}
			}
			return nil
		}
	}
	readonly := c.dry || c.cmd == "doctor" || c.cmd == "outdated"
	for _, dir := range []string{c.root, c.bin} {
		if readonly && !exists(dir) {
			continue
		}
		if e := directory(dir); e != nil {
			return e
		}
	}
	path := join(c.root, "state.db")
	if f, e := os.Lstat(path); e == nil && !f.Mode().IsRegular() {
		return usageError("Небезопасный путь базы данных")
	}
	db, e := connectDB(path, readonly)
	if e != nil {
		return e
	}
	defer db.close()
	c.db = db
	switch c.cmd {
	case "doctor":
		return c.doctor()
	case "outdated", "update":
		return c.updates()
	case "history":
		rows, e := db.query("SELECT time,action,name FROM events ORDER BY rowid")
		for _, r := range rows {
			fmt.Println(strings.Join(r, " "))
		}
		return e
	case "remove":
		return c.remove()
	case "list":
		return c.list()
	default:
		return c.installOrInfo()
	}
}

func run(args []string) error {
	o, e := parse(args)
	if e != nil {
		return e
	}
	if o.cmd == "version" {
		fmt.Println(versionLine(buildVersion), buildDate)
		return nil
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	root := join(home, ".kitpick")
	c := cli{options: o, root: root, bin: join(root, "bin"), input: bufio.NewReader(os.Stdin), interactive: terminal(os.Stdin)}
	return c.run()
}

func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		var exit *exec.ExitError
		var usage usageError
		if errors.As(e, &usage) {
			os.Exit(2)
		}
		if errors.As(e, &exit) {
			os.Exit(exit.ExitCode())
		}
		os.Exit(1)
	}
}
