package main

import (
	"os"
	"strings"
)

// Set once at startup, before any CLI or TUI workers start.
var russian bool

func tr(en, ru string) string {
	if russian {
		return ru
	}
	return en
}

func russianLocale() bool {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" {
			if i := strings.IndexAny(value, "_-.@"); i >= 0 {
				value = value[:i]
			}
			return strings.EqualFold(value, "ru")
		}
	}
	return false
}

// Strip global options only on entry. TUI actions inherit the selected language.
func globalOptions(args []string) ([]string, error) {
	russian = russianLocale()
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(rest, args[i:]...), nil
		}
		flag, value, eq := strings.Cut(args[i], "=")
		if flag != "--lang" {
			rest = append(rest, args[i])
			continue
		}
		if !eq && i+1 < len(args) {
			i++
			value = args[i]
		}
		switch value {
		case "en", "ru":
			russian = value == "ru"
		default:
			return nil, usageError(tr("Expected --lang en or --lang ru", "Укажите --lang en или --lang ru"))
		}
	}
	return rest, nil
}

func helpText() string { return tr(helpEN, helpRU) }

const helpEN = `kitpick · package management

  kitpick [--lang en|ru] COMMAND [OPTIONS]

  tui                                              Open the interactive package menu
  tui search [QUERY]                               Open search in the menu
  tui updates                                      Browse available updates
  tui history                                      Browse action history
  version, --version                               Show version, platform and build date
  self-update [--dry-run] [--yes]                  Update kitpick via Go or GitHub Releases
  setup [--brew|--pip|--pdtm|--full]               Check and install components
  install NAME|PATH [--name NAME] [--owner OWNER]  Install a package or copy a file
  search QUERY [SOURCE]                            Find packages (exact name on PyPI)
  info NAME                                        Show package details
  remove NAME [--local]                            Identify the source and confirm removal
  list [FILTER] [SOURCE]                           List installed programs
  doctor                                           Check the registry, PATH and installations
  outdated [NAME]                                  List available updates
  update [NAME] [--dry-run] [--yes]                Update one or all registered programs
  discover                                         List executables in PATH
  history                                          Show action history
  pdtm                                             Show PDTM version and directory

Use --brew, --pdtm, --apt, --dnf or --pacman with search, install, info, remove and list.
Use --pip with search, install, info and remove, or --formula and --cask with install, info and remove.
Specify a manager to remove a system package outside the registry.
Use --dry-run to preview or --yes to confirm setup, install, update, self-update and remove.
`

const helpRU = `kitpick · управление программами

  kitpick [--lang en|ru] КОМАНДА [ПАРАМЕТРЫ]

  tui                                              Интерактивное меню с установленными пакетами
  tui search [ЗАПРОС]                              Открыть поиск в меню
  tui updates                                      Открыть доступные обновления
  tui history                                      Открыть историю операций
  version, --version                               Версия, платформа и дата сборки
  self-update [--dry-run] [--yes]                  Обновить kitpick через Go или GitHub Releases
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
