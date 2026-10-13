// Package xdgpath resolves the config/state/log roots for a component without
// reference to a privileged system-wide FHS install.
//
// The previous fallbacks were absolute FHS paths (/etc/cofiswarm, /var/lib/cofiswarm,
// /var/log/cofiswarm), which pinned every component to one machine-wide tree and
// required root to create. These resolve under $HOME instead.
//
// This is the sole path resolver: the COFISWARM_ETC / COFISWARM_VAR_LIB /
// COFISWARM_VAR_LOG branches that carried the FHS tree have been removed, so a
// component no longer resolves paths from a machine-wide layout. Deployments that
// want a specific tree point XDG_CONFIG_HOME / XDG_DATA_HOME / XDG_STATE_HOME at it
// (scripts/stack-up.sh does exactly that). Per-service overrides such as
// COFISWARM_SWARM_CONFIG or RAG_SQLITE_PATH are unaffected -- those name one file,
// not a tree root.
package xdgpath

import (
	"os"
	"path/filepath"
)

// home returns $HOME, or "." when it cannot be determined, so callers get a usable
// relative path rather than one silently rooted at "/".
func home() string {
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		return "."
	}
	return h
}

func root(xdgVar string, def ...string) string {
	if v := os.Getenv(xdgVar); v != "" {
		return filepath.Join(v, "cofiswarm")
	}
	return filepath.Join(append([]string{home()}, def...)...)
}

// ConfigRoot is $XDG_CONFIG_HOME/cofiswarm, else ~/.config/cofiswarm.
func ConfigRoot() string { return root("XDG_CONFIG_HOME", ".config", "cofiswarm") }

// StateRoot is $XDG_DATA_HOME/cofiswarm, else ~/.local/share/cofiswarm — the path
// cofiswarm-rag already defaults its sqlite store to.
func StateRoot() string { return root("XDG_DATA_HOME", ".local", "share", "cofiswarm") }

// LogRoot is $XDG_STATE_HOME/cofiswarm, else ~/.local/state/cofiswarm.
func LogRoot() string { return root("XDG_STATE_HOME", ".local", "state", "cofiswarm") }

// Config joins parts onto ConfigRoot.
func Config(parts ...string) string {
	return filepath.Join(append([]string{ConfigRoot()}, parts...)...)
}

// State joins parts onto StateRoot.
func State(parts ...string) string {
	return filepath.Join(append([]string{StateRoot()}, parts...)...)
}

// Log joins parts onto LogRoot.
func Log(parts ...string) string {
	return filepath.Join(append([]string{LogRoot()}, parts...)...)
}
