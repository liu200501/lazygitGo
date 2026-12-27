package agents

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Mark is the MarkerVariable a process was started with, "" for none.
func Mark(pid int) string { return terminalMarker(pid) }

// WSLShell says that the shell, in which run is what was found, is one of WSL,
// or shows one: the distribution it is in, and the shell's MarkerVariable there.
func WSLShell(shell int, run Running) (distribution, mark string, ok bool) {
	for _, pid := range [...]int{run.PID, shell} {
		if pid == 0 {
			continue
		}
		if words := arguments(pid); len(words) > 0 && programName(words[0]) == "wsl" {
			if distribution = distributionOf(words[1:]); distribution == "" {
				distribution = defaultDistribution()
			}
			mark = terminalMarker(pid)
			return distribution, mark, true
		}
	}
	return "", "", false
}

// distributionOf is the one that arguments of wsl.exe name, "" for the default.
func distributionOf(arguments []string) string {
	for i, argument := range arguments {
		switch name, value, joined := strings.Cut(argument, "="); name {
		case "-d", "--distribution":
			if joined {
				return value
			}
			if i+1 < len(arguments) {
				return arguments[i+1]
			}
		case "-e", "--exec", "--":
			return ""
		}
	}
	return ""
}

func defaultDistribution() string {
	const at = `Software\Microsoft\Windows\CurrentVersion\Lxss`
	read := func(path, name string) string {
		key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
		if err != nil {
			return ""
		}
		defer key.Close()
		value, _, _ := key.GetStringValue(name)
		return value
	}
	if id := read(at, "DefaultDistribution"); id != "" {
		return read(at+`\`+id, "DistributionName")
	}
	return ""
}
