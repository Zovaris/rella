// Package update checks GitHub releases and replaces the running binary.
package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const repo = "Zovaris/rella"

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type release struct {
	TagName string  `json:"tag_name"`
	Assets  []asset `json:"assets"`
}

func assetName(goos, goarch string) (string, error) {
	osName := ""
	switch goos {
	case "darwin":
		osName = "macos"
	case "linux":
		osName = "linux"
	case "windows":
		osName = "windows"
	default:
		return "", fmt.Errorf("no release asset for %s", goos)
	}
	archName := ""
	switch goarch {
	case "amd64":
		archName = "x64"
	case "arm64":
		archName = "arm64"
	default:
		return "", fmt.Errorf("no release asset for %s", goarch)
	}
	ext := ""
	if goos == "windows" {
		ext = ".exe"
	}
	return "rella-" + osName + "-" + archName + ext, nil
}

func get(url string) ([]byte, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "rella")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func fetchRelease() (release, error) {
	var rel release
	b, err := get("https://api.github.com/repos/" + repo + "/releases/latest")
	if err != nil {
		return rel, err
	}
	return rel, json.Unmarshal(b, &rel)
}

func assetURL(rel release, name string) (string, error) {
	for _, a := range rel.Assets {
		if a.Name == name {
			return a.URL, nil
		}
	}
	return "", fmt.Errorf("release %s has no asset %s", rel.TagName, name)
}

func available(latest, current string) bool {
	if latest == "" {
		return false
	}
	if current == "" || current == "dev" {
		return true
	}
	return latest != current && latest != "v"+current
}

// Check returns the latest tag and whether it differs from the running version.
func Check(current string) (string, bool, error) {
	rel, err := fetchRelease()
	if err != nil {
		return "", false, err
	}
	return rel.TagName, available(rel.TagName, current), nil
}

// Apply downloads, verifies and installs the latest release binary.
func Apply(current string) (string, error) {
	rel, err := fetchRelease()
	if err != nil {
		return "", err
	}
	name, err := assetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	binaryURL, err := assetURL(rel, name)
	if err != nil {
		return "", err
	}
	sumsURL, err := assetURL(rel, "SHA256SUMS")
	if err != nil {
		return "", err
	}
	binary, err := get(binaryURL)
	if err != nil {
		return "", err
	}
	sums, err := get(sumsURL)
	if err != nil {
		return "", err
	}
	expected := ""
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == name {
			expected = fields[0]
			break
		}
	}
	digest := sha256.Sum256(binary)
	if expected == "" || hex.EncodeToString(digest[:]) != expected {
		return "", fmt.Errorf("checksum mismatch for %s", name)
	}

	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), "rella-update-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(binary); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, exe); err != nil {
		// Windows cannot overwrite a running executable; rename it aside first.
		if runtime.GOOS != "windows" {
			return "", err
		}
		old := exe + ".old"
		os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return "", err
		}
		if err := os.Rename(tmpName, exe); err != nil {
			return "", err
		}
		os.Remove(old)
	}
	return rel.TagName, nil
}
