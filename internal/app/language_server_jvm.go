package app

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// jdtlsDownloadURL is the Eclipse project's rolling build of the Java
// language server. The project publishes no GitHub releases.
const jdtlsDownloadURL = "https://download.eclipse.org/jdtls/snapshots/jdt-language-server-latest.tar.gz"

const lombokDownloadURL = "https://projectlombok.org/downloads/lombok.jar"

var javaVersionPattern = regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`)

// javaMajorVersion reads the major version of the java on PATH. The stub macOS
// puts at /usr/bin/java when no runtime is installed exits with an error.
func javaMajorVersion(ctx context.Context) (int, error) {
	java, err := languageServerLookPath("java")
	if err != nil {
		return 0, errors.New("a Java runtime is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	command := executil.CommandContext(ctx, java, "-version")
	output, err := command.CombinedOutput()
	if err != nil {
		return 0, errors.New("a Java runtime is required")
	}
	return javaMajorVersionFrom(string(output))
}

// javaMajorVersionFrom reads what java -version prints.
func javaMajorVersionFrom(output string) (int, error) {
	match := javaVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return 0, errors.New("could not read the Java version")
	}
	major, _ := strconv.Atoi(match[1])
	if major == 1 && match[2] != "" { // Java 8 reports 1.8
		major, _ = strconv.Atoi(match[2])
	}
	return major, nil
}

func requireJava(ctx context.Context, name string, minimum int) error {
	major, err := javaMajorVersion(ctx)
	if err != nil {
		return fmt.Errorf("Java %d or newer is required to run %s: %w", minimum, name, err)
	}
	if major < minimum {
		return fmt.Errorf("Java %d or newer is required to run %s; found Java %d", minimum, name, major)
	}
	return nil
}

// installKotlinLanguageServer downloads fwcd's server and keeps the archive's
// layout, since its launcher finds its jars next to itself.
func installKotlinLanguageServer(ctx context.Context, toolsDir string, profile languageServerProfile) (languageServerInstallation, error) {
	if err := requireJava(ctx, profile.Name, 17); err != nil {
		return languageServerInstallation{}, err
	}
	platform := currentLanguageServerPlatform()
	if platform.goos != "windows" {
		return installLanguageServerReleaseFor(ctx, toolsDir, profile, platform)
	}
	// The archive is the same for every system. Its Windows launcher is a batch
	// file: ending it would leave the Java it started running, holding the
	// folder's files, so Java is started here without it.
	platform.goos = "linux"
	installation, err := installLanguageServerReleaseFor(ctx, toolsDir, profile, platform)
	if err != nil {
		return languageServerInstallation{}, err
	}
	java, err := languageServerLookPath("java")
	if err != nil {
		return languageServerInstallation{}, err
	}
	libraries := filepath.Join(filepath.Dir(filepath.Dir(installation.Path)), "lib")
	launcher := filepath.Join(libraries, "lazygitgo-launcher.jar")
	if err := writeJavaLauncher(launcher, "org.javacs.kt.MainKt"); err != nil {
		return languageServerInstallation{}, fmt.Errorf("the Kotlin Language Server download has no libraries: %w", err)
	}
	return languageServerInstallation{Path: java, Arguments: []string{"-jar", launcher}}, nil
}

// writeJavaLauncher writes a jar that starts main with the jars beside it. It
// names them by themselves, so the folder can be moved.
func writeJavaLauncher(target, main string) error {
	jars, err := filepath.Glob(filepath.Join(filepath.Dir(target), "*.jar"))
	if err != nil {
		return err
	}
	if len(jars) == 0 {
		return errors.New("it has no jar files")
	}
	path := "Class-Path:"
	for _, jar := range jars {
		path += " " + (&url.URL{Path: filepath.Base(jar)}).EscapedPath()
	}
	manifest := "Manifest-Version: 1.0\r\nMain-Class: " + main + "\r\n"
	// A line holds 72 bytes at most; one that begins with a space goes on.
	for len(path) > 70 {
		manifest += path[:70] + "\r\n"
		path = " " + path[70:]
	}
	manifest += path + "\r\n\r\n"
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	entry, err := writer.Create("META-INF/MANIFEST.MF")
	if err == nil {
		_, err = entry.Write([]byte(manifest))
	}
	if err = errors.Join(err, writer.Close()); err != nil {
		return err
	}
	return os.WriteFile(target, archive.Bytes(), 0o644)
}

// installJavaLanguageServer downloads the Eclipse JDT language server and
// writes a launcher beside it that starts it with the arguments Eclipse
// documents, with a workspace folder of its own for each project.
func installJavaLanguageServer(ctx context.Context, toolsDir string, profile languageServerProfile) (languageServerInstallation, error) {
	if runtime.GOOS == "windows" {
		return languageServerInstallation{}, errors.New("Eclipse JDT Language Server has no managed installation on Windows; install it and set its path")
	}
	if err := requireJava(ctx, profile.Name, 25); err != nil {
		return languageServerInstallation{}, err
	}
	return downloadJavaLanguageServer(ctx, toolsDir)
}

func downloadJavaLanguageServer(ctx context.Context, toolsDir string) (languageServerInstallation, error) {
	archive := filepath.Join(toolsDir, ".download.tar.gz")
	if err := downloadLanguageServerRelease(ctx, jdtlsDownloadURL, archive); err != nil {
		return languageServerInstallation{}, err
	}
	defer os.Remove(archive)
	server := filepath.Join(toolsDir, "server")
	if err := os.Mkdir(server, 0o755); err != nil {
		return languageServerInstallation{}, err
	}
	if err := extractLanguageServerArchive(archive, "jdt-language-server-latest.tar.gz", server); err != nil {
		return languageServerInstallation{}, err
	}
	if matches, _ := filepath.Glob(filepath.Join(server, "plugins", "org.eclipse.equinox.launcher_*.jar")); len(matches) != 1 {
		return languageServerInstallation{}, errors.New("the Eclipse JDT Language Server download has no launcher")
	}
	// Lombok writes methods while the compiler runs, and the server sees them
	// only with Lombok loaded into it. Other projects do without.
	lombok := filepath.Join(toolsDir, "lombok.jar")
	if err := downloadLanguageServerRelease(ctx, lombokDownloadURL, lombok); err != nil {
		if ctx.Err() != nil {
			return languageServerInstallation{}, err
		}
		_ = os.Remove(lombok)
	}
	binDir := filepath.Join(toolsDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return languageServerInstallation{}, err
	}
	launcher := filepath.Join(binDir, "jdtls")
	if err := os.WriteFile(launcher, []byte(jdtlsLauncher), 0o755); err != nil {
		return languageServerInstallation{}, err
	}
	return languageServerInstallation{Path: launcher}, nil
}

// jdtlsLauncher locates everything from its own path, so the managed folder
// can be moved after the install. -data is per working directory because the
// server keeps its project model there.
const jdtlsLauncher = `#!/bin/sh
here=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd) || exit 1
server="$here/server"
launcher=$(ls "$server"/plugins/org.eclipse.equinox.launcher_*.jar 2>/dev/null | head -n 1)
[ -n "$launcher" ] || { echo "jdtls launcher not found in $server" >&2; exit 1; }
case "$(uname -s)" in
Darwin) config=config_mac ;;
*) config=config_linux ;;
esac
case "$(uname -m)" in
arm64|aarch64) [ -d "$server/${config}_arm" ] && config=${config}_arm ;;
esac
key=$(printf %s "$PWD" | cksum | cut -d' ' -f1)
data="$here/workspaces/$key"
mkdir -p "$data" || exit 1
agent=
[ -f "$here/lombok.jar" ] && agent=-javaagent:$here/lombok.jar
exec java ${agent:+"$agent"} \
  -Declipse.application=org.eclipse.jdt.ls.core.id1 \
  -Dosgi.bundles.defaultStartLevel=4 \
  -Declipse.product=org.eclipse.jdt.ls.core.product \
  -Dlog.level=ALL \
  -Xmx1G \
  --add-modules=ALL-SYSTEM \
  --add-opens java.base/java.util=ALL-UNNAMED \
  --add-opens java.base/java.lang=ALL-UNNAMED \
  -jar "$launcher" \
  -configuration "$server/$config" \
  -data "$data" "$@"
`

// installSwiftLanguageServer cannot download anything: SourceKit-LSP is part
// of the Swift toolchain, which Xcode, the Command Line Tools and swift.org
// install.
func installSwiftLanguageServer(languageServerProfile) (languageServerInstallation, error) {
	return languageServerInstallation{}, errors.New("SourceKit-LSP comes with the Swift toolchain; install Xcode or the toolchain from swift.org")
}

// installDartLanguageServer likewise: the server is a command of the Dart SDK.
func installDartLanguageServer(languageServerProfile) (languageServerInstallation, error) {
	return languageServerInstallation{}, errors.New("the Dart language server comes with the Dart SDK; install the Dart or Flutter SDK")
}
