package build

import (
	"log/slog"
	"time"
)

// These variables are overridden via ldflags by the local and release build
// scripts. The defaults keep direct `go run` and `go test` invocations honest
// without treating an unstamped development binary as a broken release.
var (
	version = "dev"
	commit  = "none"
	date    = ""
)

// dateTime is the parsed version of [date]
var dateTime time.Time

// init parses the ldflag-injected date before concurrent access.
func init() {
	if date == "" {
		return
	}
	var err error
	dateTime, err = time.Parse(time.RFC3339, date)
	if err != nil {
		slog.Warn("could not parse build date", "date", date, "err", err)
	}
}

// Version returns the current build version of Zitadel
func Version() string {
	return version
}

// Commit returns the git commit hash of the current build of Zitadel
func Commit() string {
	return commit
}

// StampCommit names the commit of a binary whose build could not stamp one, for
// a host that says at runtime what it deployed. A stamped commit stays. Call it
// before anything reads Commit concurrently.
func StampCommit(deployed string) {
	if !Stamped(commit) && Stamped(deployed) {
		commit = deployed
	}
}

// Date returns the build date of the current build of Zitadel
func Date() time.Time {
	return dateTime
}

// Stamped reports whether commit names a commit: a build script stamps the
// commit it built, or "unknown" where it could not tell, and a build without
// the script keeps the default "none".
func Stamped(commit string) bool {
	switch commit {
	case "", "none", "unknown":
		return false
	}
	return true
}
