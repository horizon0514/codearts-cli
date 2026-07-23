package core_test

import (
	"testing"

	"github.com/horizon0514/codearts-cli/internal/core"
)

func TestParseCodeArtsRemote_SSH(t *testing.T) {
	url := "git@codehub.devcloud.cn-north-4.huaweicloud.com:9f44e9a32b774dacb2e3aaca07a46758/data/phi-label.git"
	info, err := core.ParseCodeArtsRemote(url)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Region != "cn-north-4" {
		t.Errorf("region = %q, want cn-north-4", info.Region)
	}
	if info.ProjectID != "9f44e9a32b774dacb2e3aaca07a46758" {
		t.Errorf("projectID = %q", info.ProjectID)
	}
}

func TestParseCodeArtsRemote_HTTPS(t *testing.T) {
	url := "https://user@codehub.devcloud.cn-south-1.huaweicloud.com/cd130bd8357b4e7ab293a7979d1c8711/grp/repo.git"
	info, err := core.ParseCodeArtsRemote(url)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Region != "cn-south-1" {
		t.Errorf("region = %q, want cn-south-1", info.Region)
	}
	if info.ProjectID != "cd130bd8357b4e7ab293a7979d1c8711" {
		t.Errorf("projectID = %q", info.ProjectID)
	}
}

func TestParseCodeArtsRemote_NotCodeArts(t *testing.T) {
	for _, url := range []string{
		"git@github.com:horizon0514/codearts-cli.git",
		"https://gitlab.com/group/repo.git",
		"",
	} {
		if _, err := core.ParseCodeArtsRemote(url); err == nil {
			t.Errorf("expected error for %q", url)
		}
	}
}

func TestNormalizeRemote(t *testing.T) {
	cases := map[string]string{
		"  git@host:proj/repo.git\n": "git@host:proj/repo",
		"git@host:proj/repo":         "git@host:proj/repo",
	}
	for in, want := range cases {
		if got := core.NormalizeRemote(in); got != want {
			t.Errorf("NormalizeRemote(%q) = %q, want %q", in, got, want)
		}
	}
}
