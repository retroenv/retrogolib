package buildinfo

import (
	"regexp"
	"strings"
)

var pseudoVersion = regexp.MustCompile(`[-.][0-9]{14}-([0-9a-f]{12})(?:\+.*)?$`)

// Short adds a v prefix to a numeric release. For development builds,
// snapshots and Go pseudo-versions, it shows up to seven commit characters.
// A supplied commit has priority over the one in the pseudo-version.
func Short(label, commit string) string {
	match := pseudoVersion.FindStringSubmatch(label)

	switch {
	case label == "", label == developmentVersion, match != nil, strings.HasSuffix(label, "-snapshot"):
		if commit == "" && match != nil {
			commit = match[1]
		}

		if commit == "" {
			return developmentVersion
		}

		return developmentVersion + " (" + commit[:min(shortCommitLength, len(commit))] + ")"

	case label[0] >= '0' && label[0] <= '9':
		return "v" + label
	default:
		return label
	}
}
