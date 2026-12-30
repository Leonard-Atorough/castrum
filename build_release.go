//go:build release

package castrum

// debugBuild reports whether the binary is a development build. Development
// builds panic on system failure; build with -tags release for the shipped
// behavior (log and continue). See [schedule.Spec].
const debugBuild = false
