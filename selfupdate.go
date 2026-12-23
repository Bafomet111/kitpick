package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

const platform = runtime.GOOS + "-" + runtime.GOARCH
const repo = "Bafomet111/kitpick"

var (
	buildVersion   = "dev"
	buildDate      = "unknown"
	packageManager = ""
	moduleVersion  = installedModuleVersion(debug.ReadBuildInfo())
	brewBinary     = regexp.MustCompile(`/Cellar/kitpick/[^/]+/bin/kitpick$`)
	releaseTag     = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
)

// Local builds can have a VCS-derived version but lack a module checksum.
func installedModuleVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Path != "github.com/"+repo || info.Main.Sum == "" || info.Main.Version == "(devel)" {
		return ""
	}
	return info.Main.Version
}

func displayVersion() string {
	if buildVersion == "dev" && moduleVersion != "" {
		return moduleVersion
	}
	return buildVersion
}

func versionLine(tag string) string { return "kitpick " + tag + " " + platform }

// Compare validated tags without imposing a maximum component size.
func newerRelease(tag, current string) bool {
	old := strings.Split(current[1:], ".")
	for i, part := range strings.Split(tag[1:], ".") {
		a, b := strings.TrimLeft(part, "0"), strings.TrimLeft(old[i], "0")
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		if a != b {
			return a > b
		}
	}
	return false
}

func (c *cli) selfUpdate() error {
	if packageManager == "apt" {
		return usageError(tr("Update kitpick with sudo apt update && sudo apt install --only-upgrade kitpick", "Для обновления выполните sudo apt update && sudo apt install --only-upgrade kitpick"))
	}
	if buildVersion == "dev" {
		if moduleVersion != "" {
			path, err := os.Executable()
			if err != nil {
				return err
			}
			return c.updateGo(path)
		}
		return usageError(tr("Self-update is only available in release builds of kitpick", "Самообновление доступно только для релизных сборок kitpick"))
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	return c.updateBinary(&http.Client{Timeout: 90 * time.Second}, path, buildVersion)
}

func releaseFile(client *http.Client, url string, limit int64) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf(tr("File exceeds size limit · %s", "Превышен размер файла %s"), url)
	}
	return data, err
}

func (c *cli) updateBinary(client *http.Client, path, current string) error {
	// selfUpdate resolves symlinks before passing the executable path here.
	if brewBinary.MatchString(path) {
		return errors.New(tr("Homebrew manages this installation. Run brew upgrade kitpick", "Этой установкой управляет Homebrew. Выполните brew upgrade kitpick"))
	}
	original, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !original.Mode().IsRegular() {
		return fmt.Errorf(tr("Expected a regular file · %s", "Ожидается обычный файл %s"), path)
	}
	metadata, err := releaseFile(client, "https://api.github.com/repos/"+repo+"/releases/latest", 1<<20)
	if err != nil {
		return err
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err = json.Unmarshal(metadata, &release); err != nil {
		return err
	}
	tag := release.Tag
	if !releaseTag.MatchString(tag) || !releaseTag.MatchString(current) {
		return errors.New(tr("Expected a kitpick version like v1.2.3", "Ожидается версия kitpick вида v1.2.3"))
	}
	if !newerRelease(tag, current) {
		fmt.Printf(tr("kitpick %s · up to date\n", "kitpick %s · обновлений нет\n"), current)
		return nil
	}
	fmt.Printf("kitpick %s → %s · %s\n", current, tag, path)
	if c.dry {
		return nil
	}
	ok, err := c.confirm(tr("Update kitpick", "Обновить kitpick"))
	if err != nil || !ok {
		return err
	}

	base := "https://github.com/" + repo + "/releases/download/" + tag + "/"
	name := "kitpick-" + platform + ".tar.gz"
	sums, err := releaseFile(client, base+"SHA256SUMS", 64<<10)
	if err != nil {
		return err
	}
	archive, err := releaseFile(client, base+name, 32<<20)
	if err != nil {
		return err
	}
	expected := fmt.Sprintf("%x  %s", sha256.Sum256(archive), name)
	if !strings.Contains("\n"+string(sums)+"\n", "\n"+expected+"\n") {
		return fmt.Errorf(tr("Could not verify SHA-256 for %s", "Не удалось подтвердить SHA-256 для %s"), name)
	}

	dir, err := os.MkdirTemp(filepath.Dir(path), ".kitpick-update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	candidate := join(dir, "kitpick")
	if err = unpackKitpick(archive, candidate); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, candidate, "--version").Output()
	if err != nil {
		return fmt.Errorf(tr("Could not start the new kitpick: %w", "Не удалось запустить новый kitpick: %w"), err)
	}
	if !strings.HasPrefix(string(output), versionLine(tag)+" ") {
		return errors.New(tr("Kitpick version or platform does not match the release", "Версия или платформа kitpick не совпадает с релизом"))
	}
	if latest, err := os.Lstat(path); err != nil || !os.SameFile(original, latest) {
		return fmt.Errorf(tr("File %s changed during the update", "Файл %s изменился во время обновления"), path)
	}
	if err = os.Rename(candidate, path); err != nil {
		return err
	}
	fmt.Println(tr("Installed kitpick", "Установлен kitpick"), tag)
	return nil
}

func unpackKitpick(data []byte, path string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	archiveReader := tar.NewReader(gz)
	header, err := archiveReader.Next()
	if err != nil {
		return err
	}
	if header.Name != "kitpick" || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > 128<<20 {
		return errors.New(tr("Invalid kitpick archive", "Некорректный архив kitpick"))
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, archiveReader)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if _, err = archiveReader.Next(); err != io.EOF {
		return errors.New(tr("Expected an archive containing only the kitpick binary", "Ожидается архив с одним файлом kitpick"))
	}
	// Read through the gzip trailer to validate its checksum, allowing tar padding.
	n, err := io.Copy(io.Discard, io.LimitReader(gz, 1<<20))
	if n == 1<<20 {
		return errors.New(tr("Extra data in kitpick archive", "Лишние данные в архиве kitpick"))
	}
	return err
}

func (c *cli) updateGo(path string) error {
	const target = "github.com/" + repo + "@latest"
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if filepath.Base(path) != "kitpick" {
		return usageError(tr("Executable renamed. Run go install ", "Файл переименован. Выполните go install ") + target)
	}
	fmt.Printf("GOBIN=%q go install %s\n", filepath.Dir(path), target)
	if c.dry {
		return nil
	}
	ok, err := c.confirm(tr("Update kitpick", "Обновить kitpick"))
	if err != nil || !ok {
		return err
	}
	cmd := exec.Command("go", "install", target)
	cmd.Env = append(os.Environ(), "GOBIN="+filepath.Dir(path))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
