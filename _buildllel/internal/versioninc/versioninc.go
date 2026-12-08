package versioninc

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
)

var (
	versionPattern = regexp.MustCompile(`^(.*?)(\d+)([^\d]*)$`)
	fileExtractRe  = regexp.MustCompile(`(return\s+")([^"]+)(")`)
)

// Next calculates the next version string by incrementing the last number by 1.
// For example:
//   - "v0.0.3" -> "v0.0.4"
//   - "v0.0.9" -> "v0.0.10"
//   - "1.2.3"  -> "1.2.4"
func Next(current string) (string, error) {
	matches := versionPattern.FindStringSubmatch(current)
	if len(matches) < 4 {
		return "", fmt.Errorf("no numeric component found in version string %q", current)
	}

	prefix := matches[1]
	numStr := matches[2]
	suffix := matches[3]

	num, err := strconv.ParseUint(numStr, 10, 64)
	if err != nil {
		return "", fmt.Errorf("failed to parse version number %q: %w", numStr, err)
	}

	nextNum := num + 1
	return fmt.Sprintf("%s%d%s", prefix, nextNum, suffix), nil
}

// IncrementFile reads the version file at filePath (expecting a function returning a version string),
// increments the last number in the version string, rewrites the file, and returns the new version.
func IncrementFile(filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to read version file %s: %w", filePath, err)
	}

	content := string(data)
	matches := fileExtractRe.FindStringSubmatch(content)
	if len(matches) < 4 {
		return "", fmt.Errorf("unable to find version return statement in %s", filePath)
	}

	currentVersion := matches[2]
	nextVersion, err := Next(currentVersion)
	if err != nil {
		return "", fmt.Errorf("failed to compute next version for %q: %w", currentVersion, err)
	}

	updated := fileExtractRe.ReplaceAllString(content, `${1}`+nextVersion+`${3}`)

	if err := os.WriteFile(filePath, []byte(updated), 0644); err != nil {
		return "", fmt.Errorf("failed to write updated version file %s: %w", filePath, err)
	}

	return nextVersion, nil
}
