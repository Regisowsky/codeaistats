// Command package cross-compiles codeaistats into plugin/run. Run it from the repository root.
package main

import (
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

// Windows runs codeaistats.exe; on other systems the plugin/run/codeaistats script picks the binary by uname.
var targets = []struct{ goos, goarch, name string }{
	{"windows", "amd64", "codeaistats.exe"},
	{"darwin", "arm64", "codeaistats-darwin-arm64"},
	{"darwin", "amd64", "codeaistats-darwin-x86_64"},
	{"linux", "amd64", "codeaistats-linux-x86_64"},
	{"linux", "arm64", "codeaistats-linux-aarch64"},
}

func main() {
	raw, err := os.ReadFile("plugin/.claude-plugin/plugin.json")
	if err != nil {
		log.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Version == "" {
		log.Fatal("plugin.json has no version: ", err)
	}
	for _, t := range targets {
		out := filepath.Join("plugin", "run", t.name)
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -X main.version="+manifest.Version, "-o", out, "./cmd/codeaistats")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+t.goos, "GOARCH="+t.goarch)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Fatal(t.name, ": ", err)
		}
		info, err := os.Stat(out)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("%s %.1f MB", t.name, float64(info.Size())/1e6)
	}
}
