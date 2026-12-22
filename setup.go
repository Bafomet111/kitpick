package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type missingManager struct{}

func (missingManager) Error() string {
	return tr("A system package manager or Homebrew is required · kitpick setup --brew", "Нужен системный менеджер или Homebrew · kitpick setup --brew")
}

const brewInstaller = "https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh"
const pdtmModule = "github.com/projectdiscovery/pdtm/cmd/pdtm@latest"

func setupTool(name string) string {
	if path, e := exec.LookPath(name); e == nil {
		return path
	}
	if brew := binary("brew"); brew != "" {
		path := join(filepath.Dir(brew), name)
		if executable(path) {
			return path
		}
	}
	return ""
}

func pythonPath() string {
	path := setupTool("python3")
	if brew := binary("brew"); brew != "" {
		alt := join(filepath.Dir(brew), "python3")
		if path != alt && executable(alt) && len(pythonMissing(path)) > 0 {
			return alt
		}
	}
	return path
}

func pythonMissing(path string) []string {
	if path == "" {
		return []string{"Python 3.8+", "pip", "venv"}
	}
	out, e := exec.Command(path, "-I", "-c", `import sys, importlib.util
if sys.version_info < (3,8): print("Python 3.8+")
for module in ("pip","venv","ensurepip"):
    if importlib.util.find_spec(module) is None: print(module)`).Output()
	if e != nil {
		return []string{"Python 3.8+"}
	}
	return strings.Fields(string(out))
}

func reportPython() {
	path := pythonPath()
	if missing := pythonMissing(path); len(missing) > 0 {
		fmt.Println(tr("Python · missing", "Python · отсутствует"), strings.Join(missing, ", "), "→ kitpick setup --pip")
	} else {
		fmt.Println("Python + pip + venv ·", path)
	}
}

func ready(k string) bool {
	if k == "pip" {
		return len(pythonMissing(pythonPath())) == 0
	}
	return binary(k) != ""
}

func (c *cli) requireComponent(k string) error {
	// A virtual environment can bootstrap its own pip via ensurepip.
	if k == "pip" {
		missing := pythonMissing(pythonPath())
		if len(missing) == 0 || len(missing) == 1 && missing[0] == "pip" {
			return nil
		}
	} else if ready(k) {
		return nil
	}
	hint := usageError(tr("Not configured · ", "Не настроен ") + k + " · kitpick setup --" + k)
	if !c.interactive || c.dry || c.yes {
		return hint
	}
	step := *c
	step.source = k
	if e := step.setupComponents(); e != nil {
		return e
	}
	if !ready(k) {
		return hint
	}
	return nil
}

func (c *cli) prerequisite(tool string) ([]string, error) {
	packages := map[string]map[string][]string{
		"pip": {"apt": {"python3", "python3-pip", "python3-venv"}, "dnf": {"python3", "python3-pip"}, "pacman": {"python", "python-pip"}, "brew": {"python"}},
		"go":  {"apt": {"golang-go"}, "dnf": {"golang"}, "pacman": {"go"}, "brew": {"go"}},
	}
	if runtime.GOOS == "linux" {
		for _, k := range systemSources() {
			names := packages[tool][k]
			return append(c.systemCommand(k, "install", names[0]), names[1:]...), nil
		}
	}
	brew := binary("brew")
	if brew == "" && c.dry {
		fmt.Println(tr("Homebrew required · kitpick setup --brew", "Потребуется Homebrew · kitpick setup --brew"))
		brew = "brew"
	}
	if brew == "" && (c.source == "pip" || c.source == "pdtm") {
		if e := c.setupOne("brew"); e != nil {
			return nil, e
		}
		brew = binary("brew")
	}
	if brew != "" {
		return []string{brew, "install", packages[tool]["brew"][0]}, nil
	}
	return nil, missingManager{}
}

func installBrew(yes bool) error {
	dir, e := os.MkdirTemp("", "kitpick-brew-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	script := join(dir, "install.sh")
	if e = execute("", "curl", "-fsSL", brewInstaller, "-o", script); e != nil {
		return e
	}
	cmd := exec.Command("/bin/bash", script)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if yes {
		cmd.Env = append(os.Environ(), "NONINTERACTIVE=1")
	}
	return cmd.Run()
}

func installPDTM() error {
	goBin := setupTool("go")
	if goBin == "" {
		return usageError(tr("Go not found in PATH", "Go не найден в PATH"))
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	dir := join(home, "go", "bin")
	if e = os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	cmd := exec.Command(goBin, "install", pdtmModule)
	cmd.Env = append(os.Environ(), "GOBIN="+dir, "GOWORK=off")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func (c *cli) setupOne(k string) error {
	var args []string
	var e error
	switch k {
	case "brew":
		fmt.Println("Homebrew ·", brewInstaller)
	case "pip":
		args, e = c.prerequisite("pip")
	case "pdtm":
		if setupTool("go") == "" {
			args, e = c.prerequisite("go")
		}
	}
	if e != nil {
		return e
	}
	if len(args) > 0 {
		fmt.Println(tr("Command ·", "Команда ·"), strings.Join(args, " "))
	}
	if k == "pdtm" {
		fmt.Println(tr("Command · go install", "Команда · go install"), pdtmModule, "→ ~/go/bin")
	}
	if c.dry {
		return nil
	}
	label := map[string]string{"brew": "Homebrew", "pip": tr("Python with pip and venv", "Python с pip и venv"), "pdtm": "PDTM"}
	ok, e := c.confirm(tr("Install ", "Установить ") + label[k])
	if e != nil || !ok {
		return e
	}
	if len(args) > 0 {
		if e = execute("", args[0], args[1:]...); e != nil {
			return e
		}
	}
	switch k {
	case "brew":
		e = installBrew(c.yes)
	case "pdtm":
		e = installPDTM()
	}
	if e != nil {
		return e
	}
	if !ready(k) {
		return usageError(tr("Check for ", "Проверка ") + k + tr(" failed · check PATH and run kitpick doctor", " не прошла · проверьте PATH и выполните kitpick doctor"))
	}
	fmt.Println(tr("Configured ·", "Настроено ·"), k)
	return nil
}

func (c *cli) setupComponents() error {
	fmt.Printf(tr("kitpick · %s/%s · SQLite available\n", "kitpick · %s/%s · SQLite доступна\n"), runtime.GOOS, runtime.GOARCH)
	for _, k := range systemSources() {
		fmt.Println(k, "·", systemPath(k))
	}
	for _, k := range []string{"brew", "pdtm"} {
		fmt.Println(k, "·", first(binary(k), tr("not installed", "не установлен")))
	}
	reportPython()
	if c.source == "" && !c.interactive && !c.yes && !c.dry {
		fmt.Println(tr("To install, use kitpick setup --brew, --pip or --pdtm", "Для установки выберите kitpick setup --brew, --pip или --pdtm"))
		return nil
	}
	var failures []error
	for _, k := range []string{"brew", "pip", "pdtm"} {
		if c.source != "" && c.source != "full" && c.source != k || ready(k) {
			continue
		}
		if e := c.setupOne(k); e != nil {
			if errors.Is(e, missingManager{}) && c.source == "" {
				fmt.Println(k, "·", e)
				continue
			}
			failures = append(failures, fmt.Errorf("%s · %w", k, e))
		}
	}
	return errors.Join(failures...)
}
