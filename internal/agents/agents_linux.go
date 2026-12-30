package agents

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"time"
)

// Processes is the system's process table, nil when it cannot be read.
func Processes() []Process {
	folder, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer folder.Close()
	names, _ := folder.Readdirnames(-1)
	var all []Process
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		data, err := os.ReadFile("/proc/" + name + "/stat")
		if err != nil {
			continue
		}
		// "pid (name) state parent group session tty foreground ...", where the name may hold anything.
		text := string(data)
		first, last := strings.IndexByte(text, '('), strings.LastIndexByte(text, ')')
		if first < 0 || last < first {
			continue
		}
		fields := strings.Fields(text[last+1:])
		if len(fields) < 6 {
			continue
		}
		parent, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		group, _ := strconv.Atoi(fields[2])
		foreground, _ := strconv.Atoi(fields[5])
		all = append(all, Process{PID: pid, Parent: parent, Name: text[first+1 : last], Group: group, Foreground: max(foreground, 0),
			Exiting: strings.Contains("ZXx", fields[0]), Birth: birthOf(fields)})
	}
	return all
}

// birthOf is when a process began, in what /proc counts in since the system did.
func birthOf(fields []string) int64 {
	if len(fields) < 20 {
		return 0
	}
	born, _ := strconv.ParseInt(fields[19], 10, 64)
	return born
}

func bornAt(pid int) int64 {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	if len(fields) > 0 && strings.Contains("ZXx", fields[0]) {
		return 0
	}
	return birthOf(fields)
}

var memory patient[string, []byte]

// readMemory is a file of /proc that is in the process's own memory. It can hang
// for as long as the process does.
func readMemory(pid int, name string) []byte {
	file := "/proc/" + strconv.Itoa(pid) + "/" + name
	data, _ := memory.do(file, processWait, func() []byte { data, _ := os.ReadFile(file); return data })
	return data
}

func variable(pid int, name string) string { return variableIn(readMemory(pid, "environ"), name) }

func arguments(pid int) []string {
	data := readMemory(pid, "cmdline")
	if len(data) == 0 {
		return nil
	}
	var all []string
	for argument := range bytes.SplitSeq(bytes.TrimRight(data, "\x00"), []byte{0}) {
		if len(all) == maxArguments {
			break
		}
		all = append(all, string(argument))
	}
	return all
}

// ticksPerSecond is what /proc counts in, on every kernel Go runs on.
const ticksPerSecond = 100

func startTime(pid int) (time.Time, bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return time.Time{}, false
	}
	fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	system, err := os.ReadFile("/proc/stat")
	if err != nil || len(fields) < 20 {
		return time.Time{}, false
	}
	_, rest, _ := strings.Cut(string(system), "\nbtime ")
	boot, _, _ := strings.Cut(rest, "\n")
	seconds, bootErr := strconv.ParseInt(boot, 10, 64)
	ticks, err := strconv.ParseInt(fields[19], 10, 64)
	if err != nil || bootErr != nil {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0).Add(time.Duration(ticks) * time.Second / ticksPerSecond), true
}

// programFile is the file a process runs, "" where the system does not say.
func programFile(pid int) string {
	file, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	return file
}
