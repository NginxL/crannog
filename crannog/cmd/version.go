package cmd

import "runtime/debug"

// version is set at build time via
// -ldflags "-X github.com/hettiger/crannog/crannog/cmd.version=..."
var version = "dev"

// Version returns the version --version prints: the one set at build
// time, else the module version Go recorded (go install sets it, a plain
// go build does not), else "dev".
func Version() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}
