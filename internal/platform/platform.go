// Package platform is where the operating systems differ in small ways that
// several packages need. Whatever only one package needs is next to it, in a
// file with the name of the system.
package platform

// The systems Gapura runs on, as templates and nodes name them.
const (
	Linux   = "linux"
	MacOS   = "macos"
	Windows = "windows"
)

// Title is how people call a system.
func Title(name string) string {
	switch name {
	case Linux:
		return "Linux"
	case MacOS:
		return "macOS"
	case Windows:
		return "Windows"
	}
	return name
}
