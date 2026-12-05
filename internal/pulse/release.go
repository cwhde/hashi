package pulse

import (
	"bytes"
)

// ReleaseTag names the Gitea release whose agent binaries installs use (08 §1, §6).
// Release builds inject this via -ldflags "-X git.juzo.io/juzo/hashi/internal/pulse.ReleaseTag=vX.Y.Z"
// so no manual commit is needed to bump it before tagging.
var ReleaseTag = "v1.4.2"

// Image is the agent image for Compose: latest, which the release moves on every version tag, so an image updater keeps
// Docker agents current (ADR 0003).
func Image() string { return "git.juzo.io/juzo/hashi-pulse:latest" }

// ReleaseBase is where that release's files are.
func ReleaseBase() string {
	return "https://git.juzo.io/juzo/hashi/releases/download/" + ReleaseTag
}

// Script is the install script with this version's release as its download source.
func Script() []byte {
	return bytes.ReplaceAll(InstallScript, []byte("@@RELEASE_BASE@@"), []byte(ReleaseBase()))
}
