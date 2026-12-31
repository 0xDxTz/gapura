//go:build !linux

package platformtest

// Odd is a name that is not UTF-8, where files can have such names, and
// otherwise one that looks the same in the panel.
const Odd = "odd\uFFFD"
