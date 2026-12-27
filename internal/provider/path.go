package provider

import (
	"regexp"
	"strings"
)

var drivePath = regexp.MustCompile(`^[a-zA-Z]:[\\/]`)

// IsDrivePath reports whether path starts with a Windows drive.
func IsDrivePath(path string) bool { return drivePath.MatchString(path) }

// NormalizePath gives Windows paths an uppercase drive and forward slashes, so
// that one directory always yields one project name.
func NormalizePath(path string) string {
	if !IsDrivePath(path) {
		return path
	}
	return strings.ToUpper(path[:1]) + strings.ReplaceAll(path[1:], `\`, "/")
}
