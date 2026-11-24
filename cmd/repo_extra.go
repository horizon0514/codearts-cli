package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/horizon0514/codearts-cli/internal/client"
	"github.com/horizon0514/codearts-cli/internal/core"
	"github.com/horizon0514/codearts-cli/internal/output"
)

type repoRequestOpts struct {
	repoArg  string
	queries  []string
	body     string
	bodyFile string
	dryRun   bool
}

func addRepoRequestFlags(cmd *cobra.Command, o *repoRequestOpts, body bool) {
	cmd.Flags().StringArrayVar(&o.queries, "query", nil, "Query parameter key=value (repeatable)")
	if body {
		cmd.Flags().StringVar(&o.body, "body", "", "JSON request body")
		cmd.Flags().StringVar(&o.bodyFile, "body-file", "", "Path to a JSON request body")
	}
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
}

func runRepoRequest(cmd *cobra.Command, o *repoRequestOpts, method, path string, query url.Values, body interface{}) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	repoID, err := resolveRepoID(cfg, o.repoArg)
	if err != nil {
		return err
	}
	path = strings.ReplaceAll(path, "{repository_id}", strconv.Itoa(repoID))
	for _, pair := range o.queries {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return fmt.Errorf("--query must be key=value, got %q", pair)
		}
		query.Add(key, value)
	}
	if o.body != "" || o.bodyFile != "" {
		raw, err := FirstNonEmpty("--body", o.body, "--body-file", o.bodyFile)
		if err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			return fmt.Errorf("parse body JSON: %w", err)
		}
	}
	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{"method": method, "path": path, "query": query, "body": body})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.RepoJSON(context.Background(), repoID, method, path, query, body)
	if err != nil {
		return err
	}
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

func newRepoMRResourceCmd(name, method, suffix, description string, withBody bool) *cobra.Command {
	o := &repoRequestOpts{}
	cmd := &cobra.Command{
		Use: name + " [repository_id] <merge_request_iid>", Short: description,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args)
			if err != nil {
				return err
			}
			o.repoArg = repoArg
			path := fmt.Sprintf("/v4/repositories/{repository_id}/merge-requests/%d%s", iid, suffix)
			var body interface{}
			if withBody && o.body == "" && o.bodyFile == "" {
				body = map[string]interface{}{}
			}
			return runRepoRequest(cmd, o, method, path, url.Values{}, body)
		},
	}
	addRepoRequestFlags(cmd, o, withBody)
	return cmd
}

func newRepoBranchCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "branch", Short: "Repository branch operations"}
	for _, spec := range []struct {
		name, method, path, short string
		body                      bool
	}{
		{"list", "GET", "/v4/repositories/{repository_id}/repository/branches", "List repository branches", false},
		{"show", "GET", "/v4/repositories/{repository_id}/repository/branch", "Show a branch and its latest commit SHA", false},
		{"create", "POST", "/v4/repositories/{repository_id}/repository/branches", "Create a branch", true},
		{"delete", "DELETE", "/v4/repositories/{repository_id}/repository/branch", "Delete a branch", false},
	} {
		spec := spec
		o := &repoRequestOpts{}
		sub := &cobra.Command{
			Use: spec.name + " [repository_id]", Short: spec.short, Args: cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				if len(args) == 1 {
					o.repoArg = args[0]
				}
				query := url.Values{}
				if spec.name == "show" || spec.name == "delete" {
					name, _ := cmd.Flags().GetString("name")
					if name == "" {
						return fmt.Errorf("--name is required")
					}
					query.Set("branch_name", name)
				}
				var body interface{}
				if spec.name == "create" {
					name, _ := cmd.Flags().GetString("name")
					ref, _ := cmd.Flags().GetString("ref")
					if o.body == "" && o.bodyFile == "" {
						if name == "" || ref == "" {
							return fmt.Errorf("--name and --ref are required (or pass --body)")
						}
						body = map[string]interface{}{"branch": name, "ref": ref}
					}
				}
				return runRepoRequest(cmd, o, spec.method, spec.path, query, body)
			},
		}
		if spec.name != "list" {
			sub.Flags().String("name", "", "Branch name")
		}
		if spec.name == "create" {
			sub.Flags().String("ref", "", "Source branch, tag, or commit SHA")
		}
		addRepoRequestFlags(sub, o, spec.body)
		cmd.AddCommand(sub)
	}
	return cmd
}

func newRepoMRCommentUpdateCmd() *cobra.Command {
	o := &repoRequestOpts{}
	var bodyText string
	cmd := &cobra.Command{
		Use: "update [repository_id] <merge_request_iid> <discussion_id>", Short: "Update a merge request discussion",
		Args: cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			iidArgs := args[:len(args)-1]
			repoArg, iid, err := splitRepoIIDArgs(iidArgs)
			if err != nil {
				return err
			}
			o.repoArg = repoArg
			path := fmt.Sprintf("/v4/repositories/{repository_id}/merge-requests/%d/discussions/%s", iid, url.PathEscape(args[len(args)-1]))
			var body interface{}
			if o.body == "" && o.bodyFile == "" {
				if bodyText == "" {
					return fmt.Errorf("--text is required (or pass --body)")
				}
				body = map[string]interface{}{"body": bodyText}
			}
			return runRepoRequest(cmd, o, "PUT", path, url.Values{}, body)
		},
	}
	cmd.Flags().StringVar(&bodyText, "text", "", "New discussion text")
	addRepoRequestFlags(cmd, o, true)
	return cmd
}

func newRepoMRCommentDeleteCmd() *cobra.Command {
	o := &repoRequestOpts{}
	cmd := &cobra.Command{
		Use: "delete [repository_id] <merge_request_iid> <discussion_id> <note_id>", Short: "Delete a merge request discussion note",
		Args: cobra.RangeArgs(3, 4),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args[:len(args)-2])
			if err != nil {
				return err
			}
			o.repoArg = repoArg
			path := fmt.Sprintf("/v4/repositories/{repository_id}/merge-requests/%d/discussions/%s/notes/%s", iid, url.PathEscape(args[len(args)-2]), url.PathEscape(args[len(args)-1]))
			return runRepoRequest(cmd, o, "DELETE", path, url.Values{}, nil)
		},
	}
	addRepoRequestFlags(cmd, o, false)
	return cmd
}

func newRepoItemCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "item", Short: "Work-item code association operations"}
	o := &repoRequestOpts{}
	var projectID string
	sub := &cobra.Command{
		Use: "commits <item_id>", Short: "List commits associated with a work item", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return err
			}
			if projectID == "" {
				projectID = cfg.ProjectID
			}
			if projectID == "" {
				return fmt.Errorf("--project-id or configured projectId is required")
			}
			path := fmt.Sprintf("/v4/projects/%s/items/%s/commits", url.PathEscape(projectID), url.PathEscape(args[0]))
			var out interface{}
			if o.dryRun {
				output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
				output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{"method": "GET", "path": path})
				return nil
			}
			cli, err := client.New(cfg)
			if err != nil {
				return err
			}
			query := url.Values{}
			for _, pair := range o.queries {
				key, value, ok := strings.Cut(pair, "=")
				if !ok || key == "" {
					return fmt.Errorf("--query must be key=value")
				}
				query.Add(key, value)
			}
			if err := cli.Do(context.Background(), "GET", cli.RepoEndpoint(), path, query, nil, &out); err != nil {
				return err
			}
			output.PrintJSON(cmd.OutOrStdout(), out)
			return nil
		},
	}
	sub.Flags().StringVar(&projectID, "project-id", "", "CodeArts project UUID (default: configured projectId)")
	addRepoRequestFlags(sub, o, false)
	cmd.AddCommand(sub)
	return cmd
}
