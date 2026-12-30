//go:build !windows

package executil

// HostingEnvironment is environment as it is: no console windows open here.
func HostingEnvironment(environment []string) []string { return environment }
