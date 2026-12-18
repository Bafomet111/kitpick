package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const platform = runtime.GOOS + "-" + runtime.GOARCH
const repo = "Bafomet111/toolbox"

var (
	buildVersion = "dev"
	buildDate    = "unknown"
	releaseTag   = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
)

func versionLine(tag string) string { return "toolbox " + tag + " " + platform }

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
	if buildVersion == "dev" {
		return usageError("Самообновление доступно только для релизных сборок toolbox")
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
		return nil, fmt.Errorf("Превышен размер файла %s", url)
	}
	return data, err
}

func (c *cli) updateBinary(client *http.Client, path, current string) error {
	original, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !original.Mode().IsRegular() {
		return fmt.Errorf("Ожидается обычный файл %s", path)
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
		return fmt.Errorf("Ожидается версия toolbox вида v1.2.3")
	}
	if !newerRelease(tag, current) {
		fmt.Printf("toolbox %s · обновлений нет\n", current)
		return nil
	}
	fmt.Printf("toolbox %s → %s · %s\n", current, tag, path)
	if c.dry {
		return nil
	}
	ok, err := c.confirm("Обновить toolbox")
	if err != nil || !ok {
		return err
	}

	base := "https://github.com/" + repo + "/releases/download/" + tag + "/"
	name := "toolbox-" + platform + ".tar.gz"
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
		return fmt.Errorf("Не удалось подтвердить SHA-256 для %s", name)
	}

	dir, err := os.MkdirTemp(filepath.Dir(path), ".toolbox-update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	candidate := join(dir, "toolbox")
	if err = unpackToolbox(archive, candidate); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, candidate, "--version").Output()
	if err != nil {
		return fmt.Errorf("Не удалось запустить новый toolbox: %w", err)
	}
	if !strings.HasPrefix(string(output), versionLine(tag)+" ") {
		return fmt.Errorf("Версия или платформа toolbox не совпадает с релизом")
	}
	if latest, err := os.Lstat(path); err != nil || !os.SameFile(original, latest) {
		return fmt.Errorf("Файл %s изменился во время обновления", path)
	}
	if err = os.Rename(candidate, path); err != nil {
		return err
	}
	fmt.Println("Установлен toolbox", tag)
	return nil
}

func unpackToolbox(data []byte, path string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	header, err := tr.Next()
	if err != nil {
		return err
	}
	if header.Name != "toolbox" || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > 128<<20 {
		return fmt.Errorf("Некорректный архив toolbox")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, tr)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if _, err = tr.Next(); err != io.EOF {
		return fmt.Errorf("Ожидается архив с одним файлом toolbox")
	}
	// Read through the gzip trailer to validate its checksum, allowing tar padding.
	n, err := io.Copy(io.Discard, io.LimitReader(gz, 1<<20))
	if n == 1<<20 {
		return fmt.Errorf("Лишние данные в архиве toolbox")
	}
	return err
}
