package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/horizon0514/codearts-cli/internal/client"
	"github.com/horizon0514/codearts-cli/internal/core"
)

// splitRepoIIDArgs parses "[repository_id] <merge_request_iid>" positional
// args. With two args the first is the explicit repo id (returned raw for
// resolveRepoID) and the second the iid; with one arg the repo id is left
// empty (resolved later from the cwd remote) and the arg is the iid.
func splitRepoIIDArgs(args []string) (repoArg string, iid int, err error) {
	iidArg := args[0]
	if len(args) == 2 {
		repoArg, iidArg = args[0], args[1]
	}
	iid, err = strconv.Atoi(iidArg)
	if err != nil || iid <= 0 {
		return "", 0, fmt.Errorf("merge_request_iid must be a positive integer, got %q", iidArg)
	}
	return repoArg, iid, nil
}

// resolveProjectID returns explicit when non-empty; otherwise it parses the
// current directory's git remote for the project UUID and, as a side effect,
// points cfg.Region at the repo's region so the request is signed correctly.
func resolveProjectID(cfg *core.Config, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	info, err := currentRemoteInfo(cfg)
	if err != nil {
		return "", err
	}
	return info.ProjectID, nil
}

// resolveRepoID returns ParseRepoID(explicit) when explicit is non-empty;
// otherwise it resolves the current directory's git remote to a numeric repo
// id, using and populating the global cache (cfg.Repos). It also updates
// cfg.Region to the repo's region for correct signing.
func resolveRepoID(cfg *core.Config, explicit string) (int, error) {
	if explicit != "" {
		return ParseRepoID(explicit)
	}
	ref, err := resolveCurrentRepo(cfg)
	if err != nil {
		return 0, err
	}
	return ref.RepoID, nil
}

// currentRemoteInfo reads the cwd git remote and parses region+project from it,
// setting cfg.Region so callers sign against the repo's region.
func currentRemoteInfo(cfg *core.Config) (*core.RemoteInfo, error) {
	url, err := core.GitRemoteURL("")
	if err != nil {
		return nil, fmt.Errorf("no repo id given and could not read the git remote — pass it explicitly, or run inside a CodeArts repo: %w", err)
	}
	info, err := core.ParseCodeArtsRemote(url)
	if err != nil {
		return nil, err
	}
	if info.Region != "" {
		cfg.Region = info.Region
	}
	return info, nil
}

// resolveCurrentRepo maps the cwd git remote to its CodeArts repo, hitting the
// cache first and falling back to a repo-list lookup (matching ssh_url /
// https_url) that is then cached to the global config.
func resolveCurrentRepo(cfg *core.Config) (*core.RepoRef, error) {
	url, err := core.GitRemoteURL("")
	if err != nil {
		return nil, fmt.Errorf("no repo id given and could not read the git remote — pass it explicitly, or run inside a CodeArts repo: %w", err)
	}
	key := core.NormalizeRemote(url)

	if ref, ok := cfg.Repos[key]; ok && ref.RepoID != 0 {
		if ref.Region != "" {
			cfg.Region = ref.Region
		}
		return ref, nil
	}

	info, err := core.ParseCodeArtsRemote(url)
	if err != nil {
		return nil, err
	}
	cfg.Region = info.Region

	cli, err := client.New(cfg)
	if err != nil {
		return nil, err
	}
	repoID, err := lookupRepoID(cli, info.ProjectID, key)
	if err != nil {
		return nil, err
	}

	ref := &core.RepoRef{ProjectID: info.ProjectID, RepoID: repoID, Region: info.Region}
	if cfg.Repos == nil {
		cfg.Repos = map[string]*core.RepoRef{}
	}
	cfg.Repos[key] = ref
	// Best-effort cache write; resolution already succeeded, so a save error
	// shouldn't fail the command — it just means we look up again next time.
	_ = core.Save(cfg)
	return ref, nil
}

// lookupRepoID lists the project's repositories and returns the numeric id of
// the one whose ssh_url or https_url matches normRemote (both normalized).
func lookupRepoID(cli *client.Client, projectID, normRemote string) (int, error) {
	resp, err := cli.ListRepositories(context.Background(), projectID, 0, 0, "")
	if err != nil {
		return 0, err
	}
	raw, _ := json.Marshal(resp)
	var parsed struct {
		Result struct {
			Repositories []struct {
				RepositoryID   int    `json:"repository_id"`
				RepositoryName string `json:"repository_name"`
				SSHURL         string `json:"ssh_url"`
				HTTPSURL       string `json:"https_url"`
			} `json:"repositories"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return 0, fmt.Errorf("parse repo list: %w", err)
	}
	for _, r := range parsed.Result.Repositories {
		if core.NormalizeRemote(r.SSHURL) == normRemote || core.NormalizeRemote(r.HTTPSURL) == normRemote {
			return r.RepositoryID, nil
		}
	}
	return 0, fmt.Errorf("no repository in project %s matches the current git remote (%s)", projectID, normRemote)
}
