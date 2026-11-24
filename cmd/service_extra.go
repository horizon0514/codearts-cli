package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/horizon0514/codearts-cli/internal/client"
	"github.com/horizon0514/codearts-cli/internal/core"
	"github.com/horizon0514/codearts-cli/internal/output"
)

type serviceRequestOpts struct {
	projectID string
	queries   []string
	body      string
	bodyFile  string
	dryRun    bool
}

func addServiceRequestFlags(cmd *cobra.Command, o *serviceRequestOpts, body bool) {
	cmd.Flags().StringVar(&o.projectID, "project-id", "", "CodeArts project UUID (default: configured projectId)")
	cmd.Flags().StringArrayVar(&o.queries, "query", nil, "Query parameter key=value (repeatable)")
	if body {
		cmd.Flags().StringVar(&o.body, "body", "", "JSON request body")
		cmd.Flags().StringVar(&o.bodyFile, "body-file", "", "Path to a JSON request body")
	}
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
}

func runServiceRequest(cmd *cobra.Command, o *serviceRequestOpts, service, method, path string, body interface{}) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if o.projectID == "" {
		o.projectID = cfg.ProjectID
	}
	if strings.Contains(path, "{project_id}") {
		if o.projectID == "" {
			return fmt.Errorf("--project-id or configured projectId is required")
		}
		path = strings.ReplaceAll(path, "{project_id}", url.PathEscape(o.projectID))
	}
	query := url.Values{}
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
	} else if body == nil && (method == "POST" || method == "PUT" || method == "PATCH") {
		body = map[string]interface{}{}
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	endpoint, err := cli.ServiceEndpoint(service)
	if err != nil {
		return err
	}
	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{"method": method, "path": path, "query": query, "body": body})
		return nil
	}
	var out interface{}
	if err := cli.Do(context.Background(), method, endpoint, path, query, body, &out); err != nil {
		return err
	}
	output.PrintJSON(cmd.OutOrStdout(), out)
	return nil
}

func newPipelineExtraCmds() []*cobra.Command {
	o := &serviceRequestOpts{}
	var branch, commit, mergeID string
	var showJobs bool
	runs := &cobra.Command{
		Use: "runs <pipeline_id>", Short: "List pipeline runs (filter by branch or commit)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var body interface{}
			if o.body == "" && o.bodyFile == "" {
				filter := map[string]interface{}{}
				if branch != "" {
					filter["source_branch"] = branch
				}
				if commit != "" {
					filter["commit_id"] = commit
				}
				if mergeID != "" {
					filter["merge_id"] = mergeID
				}
				if showJobs {
					filter["show_job_details"] = true
				}
				body = filter
			}
			return runServiceRequest(cmd, o, "pipeline", "POST", "/v5/{project_id}/api/pipelines/"+url.PathEscape(args[0])+"/pipeline-runs/list", body)
		},
	}
	addServiceRequestFlags(runs, o, true)
	runs.Flags().StringVar(&branch, "branch", "", "Filter by source branch")
	runs.Flags().StringVar(&commit, "commit", "", "Filter by commit SHA")
	runs.Flags().StringVar(&mergeID, "mr", "", "Filter by merge request IID")
	runs.Flags().BoolVar(&showJobs, "jobs", false, "Include stage and job details")

	detailOpts := &serviceRequestOpts{}
	detail := &cobra.Command{
		Use: "show <pipeline_id>", Short: "Show pipeline definition, stages, jobs, and parameters", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServiceRequest(cmd, detailOpts, "pipeline", "GET", "/v5/{project_id}/api/pipelines/"+url.PathEscape(args[0]), nil)
		},
	}
	addServiceRequestFlags(detail, detailOpts, false)
	return []*cobra.Command{runs, detail}
}

func newDeployCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "deploy", Short: "CodeArts Deploy operations"}
	listOpts := &serviceRequestOpts{}
	list := &cobra.Command{
		Use: "list", Short: "List deployment tasks", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServiceRequest(cmd, listOpts, "deploy", "GET", "/v2/{project_id}/tasks/list", nil)
		},
	}
	addServiceRequestFlags(list, listOpts, false)
	cmd.AddCommand(list)
	for _, spec := range []struct {
		name, method, path, short string
		body                      bool
	}{
		{"show", "GET", "/v2/tasks/{task_id}", "Show deployment task detail", false},
		{"history", "GET", "/v2/{project_id}/task/{task_id}/history", "List deployment task execution history", false},
		{"run", "POST", "/v2/tasks/{task_id}/start", "Start a deployment task", true},
	} {
		spec := spec
		o := &serviceRequestOpts{}
		sub := &cobra.Command{
			Use: spec.name + " <task_id>", Short: spec.short, Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				var body interface{}
				if spec.body && o.body == "" && o.bodyFile == "" {
					body = map[string]interface{}{}
				}
				path := strings.ReplaceAll(spec.path, "{task_id}", url.PathEscape(args[0]))
				return runServiceRequest(cmd, o, "deploy", spec.method, path, body)
			},
		}
		addServiceRequestFlags(sub, o, spec.body)
		cmd.AddCommand(sub)
	}
	return cmd
}

func newArtifactCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "artifact", Short: "CodeArts Artifact operations"}
	for _, spec := range []struct{ name, path, short string }{
		{"versions", "/v5/{project_id}/versions", "List artifact versions"},
		{"latest", "/devreposerver/v5/{project_id}/files/version", "List latest artifact version files"},
	} {
		spec := spec
		o := &serviceRequestOpts{}
		sub := &cobra.Command{
			Use: spec.name, Short: spec.short, Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				return runServiceRequest(cmd, o, "artifact", "GET", spec.path, nil)
			},
		}
		addServiceRequestFlags(sub, o, false)
		cmd.AddCommand(sub)
	}
	return cmd
}
