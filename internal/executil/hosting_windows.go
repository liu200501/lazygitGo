//go:build windows

package executil

// HostingEnvironment is environment for a run of gh in the background. After
// one run in a hundred, gh (as of 2.92) starts itself again to send telemetry,
// detached from any console; that process then runs tzutil.exe, for which
// Windows opens a visible console window. Without telemetry there is none.
func HostingEnvironment(environment []string) []string {
	return append(environment[:len(environment):len(environment)], "GH_TELEMETRY=false")
}
