// Command package cross-compiles codeaistats into plugin/run. Run it from the repository root.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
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
	server := flag.String("server", "", "server the binaries report to, for development")
	release := flag.Bool("zip", false, "also write the release archive to dist/")
	flag.Parse()
	if *release && *server != "" {
		log.Fatal("a release archive cannot point at a development server")
	}
	version, err := version()
	if err != nil {
		log.Fatal(err)
	}
	flags := "-s -w -X main.version=" + version
	if *server != "" {
		flags += " -X main.server=" + *server
	}
	for _, t := range targets {
		out := filepath.Join("plugin", "run", t.name)
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", flags, "-o", out, "./cmd/codeaistats")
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
	if !*release {
		return
	}
	name := "codeaistats-" + version + ".zip"
	sum, err := archive("plugin", filepath.Join("dist", name))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Attach dist/%s to the release v%s, then set the source in .claude-plugin/marketplace.json to:\n", name, version)
	source, _ := json.Marshal(map[string]string{
		"source": "archive", "url": "https://github.com/Regisowsky/codeaistats/releases/download/v" + version + "/" + name, "sha256": sum,
	})
	fmt.Println(string(source))
}

func version() (string, error) {
	raw, err := os.ReadFile("plugin/.claude-plugin/plugin.json")
	if err != nil {
		return "", err
	}
	var manifest struct {
		Version string `json:"version"`
	}
	err = json.Unmarshal(raw, &manifest)
	if err == nil && manifest.Version == "" {
		err = fmt.Errorf("plugin.json has no version")
	}
	return manifest.Version, err
}
