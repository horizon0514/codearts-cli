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

type apiOpts struct {
	service  string
	queries  []string
	bodyJSON string
	bodyFile string
	dryRun   bool
}

// ParseAPIPath validates an API path and combines inline and repeated query parameters.
func ParseAPIPath(raw string, pairs []string) (string, url.Values, error) {
	return parseAPIPath(raw, pairs)
}

func newAPICmd() *cobra.Command {
	o := &apiOpts{}
	cmd := &cobra.Command{
		Use:   "api <METHOD> <PATH>",
		Short: "Call a CodeArts JSON API with automatic AK/SK signing",
		Long: `Call any CodeArts JSON API using the configured credentials, region,
and gateway. The service determines the fixed Huawei signing endpoint;
arbitrary hosts are never signed.

    codearts-cli api GET /v4/repositories/123/merge-requests/173/changes
    codearts-cli api GET /v4/repositories/123/branches --query 'search=feature/x'
    codearts-cli api PUT /v4/repositories/123/merge-requests/173/merge \
      --body '{"squash":true,"force_remove_source_branch":true}'

Services: repo (default), pipeline, issue, build, deploy, artifact.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAPI(cmd, o, args[0], args[1])
		},
	}
	cmd.Flags().StringVar(&o.service, "service", "repo", "CodeArts service: repo | pipeline | issue | build | deploy | artifact")
	cmd.Flags().StringArrayVar(&o.queries, "query", nil, "Query parameter key=value (repeatable; values are URL encoded)")
	cmd.Flags().StringVar(&o.bodyJSON, "body", "", "JSON request body")
	cmd.Flags().StringVar(&o.bodyFile, "body-file", "", "Path to a JSON request body")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func parseAPIPath(raw string, pairs []string) (string, url.Values, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") || strings.HasPrefix(raw, "//") {
		return "", nil, fmt.Errorf("path must be an absolute API path without a scheme or host, got %q", raw)
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if segment == ".." {
			return "", nil, fmt.Errorf("path cannot contain '..' segments")
		}
	}
	query := parsed.Query()
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return "", nil, fmt.Errorf("--query must be key=value, got %q", pair)
		}
		query.Add(key, value)
	}
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	return parsed.String(), query, nil
}

func runAPI(cmd *cobra.Command, o *apiOpts, method, rawPath string) error {
	method = strings.ToUpper(method)
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD":
	default:
		return fmt.Errorf("unsupported HTTP method %q", method)
	}
	path, query, err := parseAPIPath(rawPath, o.queries)
	if err != nil {
		return err
	}
	var body interface{}
	rawBody, err := FirstNonEmpty("--body", o.bodyJSON, "--body-file", o.bodyFile)
	if err != nil {
		return err
	}
	if rawBody != "" {
		if err := json.Unmarshal([]byte(rawBody), &body); err != nil {
			return fmt.Errorf("parse body JSON: %w", err)
		}
	} else if method == "POST" || method == "PUT" || method == "PATCH" {
		body = map[string]interface{}{}
	}
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	endpoint, err := cli.ServiceEndpoint(o.service)
	if err != nil {
		return err
	}
	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method": method, "service": o.service, "endpoint": endpoint,
			"path": path, "query": query, "body": body,
		})
		return nil
	}
	resp, err := cli.RawAPI(context.Background(), o.service, method, path, query, body)
	if err != nil {
		return err
	}
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}
