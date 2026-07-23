package core

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// CodeArts Repo (CodeHub) remote URLs embed the region and project UUID, e.g.
//
//	ssh:   git@codehub.devcloud.cn-north-4.huaweicloud.com:<projectId>/<group>/<repo>.git
//	https: https://user@codehub.devcloud.cn-north-4.huaweicloud.com/<projectId>/<group>/<repo>.git
//
// The numeric repository id is NOT in the URL — only the repo name/path — so it
// still requires a repo-list lookup, but region + projectId come for free.
var codeArtsRemoteRe = regexp.MustCompile(
	`codehub\.devcloud\.([a-z0-9-]+)\.huaweicloud\.com[:/]([0-9a-f]{32})/`,
)

// RemoteInfo is the region + project parsed out of a CodeArts remote URL.
type RemoteInfo struct {
	Region    string
	ProjectID string
}

// ParseCodeArtsRemote extracts the region and project UUID from a CodeArts
// CodeHub remote URL (ssh or https form). It returns an error if the URL is
// not a recognizable CodeArts remote.
func ParseCodeArtsRemote(raw string) (*RemoteInfo, error) {
	m := codeArtsRemoteRe.FindStringSubmatch(raw)
	if m == nil {
		return nil, fmt.Errorf("not a CodeArts repo remote: %q", raw)
	}
	return &RemoteInfo{Region: m[1], ProjectID: m[2]}, nil
}

// NormalizeRemote canonicalizes a remote URL for use as a cache key and for
// matching against repo-list ssh_url/https_url: trims whitespace and a single
// trailing ".git".
func NormalizeRemote(raw string) string {
	return strings.TrimSuffix(strings.TrimSpace(raw), ".git")
}

// GitRemoteURL returns the URL of the given git remote (default "origin") for
// the current working directory, or an error if not in a git repo / no such
// remote.
func GitRemoteURL(remote string) (string, error) {
	if remote == "" {
		remote = "origin"
	}
	out, err := exec.Command("git", "remote", "get-url", remote).Output()
	if err != nil {
		return "", fmt.Errorf("git remote get-url %s: %w", remote, err)
	}
	url := strings.TrimSpace(string(out))
	if url == "" {
		return "", fmt.Errorf("git remote %q has no URL", remote)
	}
	return url, nil
}
