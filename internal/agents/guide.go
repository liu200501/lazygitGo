package agents

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
)

// Guide teaches agents the commands for the terminals. It is a skill, which an
// agent reads when a task calls for it.
//
//go:embed guide/SKILL.md
var Guide []byte

// guideFiles are the places agents look for skills in: one that many share, and
// Claude Code's own.
func guideFiles() []string {
	var files []string
	if home, err := os.UserHomeDir(); err == nil {
		files = append(files, filepath.Join(home, ".agents", "skills", "lazygitgo", "SKILL.md"))
	}
	if claude := expandTilde(homeFolder("CLAUDE_CONFIG_DIR", ".claude")); claude != "" {
		if info, err := os.Stat(claude); err == nil && info.IsDir() {
			files = append(files, filepath.Join(claude, "skills", "lazygitgo", "SKILL.md"))
		}
	}
	return files
}

func guideText() []byte { return bytes.ReplaceAll(Guide, []byte("\r\n"), []byte("\n")) }

// GuideState says whether agents have the guide, and where.
func GuideState() (ReporterState, []string) {
	state := ReporterPresent
	files := guideFiles()
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return ReporterAbsent, files
		}
		if !bytes.Equal(data, guideText()) {
			state = ReporterOutdated
		}
	}
	return state, files
}

func InstallGuide() error {
	for _, file := range guideFiles() {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := replaceFile(file, guideText()); err != nil {
			return err
		}
	}
	return nil
}

func UninstallGuide() error {
	for _, file := range guideFiles() {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		_ = os.Remove(filepath.Dir(file))
	}
	return nil
}
