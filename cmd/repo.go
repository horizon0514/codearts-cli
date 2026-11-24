package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/horizon0514/codearts-cli/internal/client"
	"github.com/horizon0514/codearts-cli/internal/core"
	"github.com/horizon0514/codearts-cli/internal/output"
)

// ParseRepoID rejects anything that isn't a pure positive integer (no
// hex, no leading signs, no whitespace). Earlier this used fmt.Sscanf
// which silently truncated UUIDs to their leading digit run — e.g. the
// UUID "759278ab..." quietly parsed as 759278. That would quietly send
// the request to the wrong repository, so we reject non-numeric input
// up-front.
func ParseRepoID(raw string) (int, error) {
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf(
			"repository_id must be a positive integer, got %q — note that repo_id is the numeric repo ID (visible in CodeArts Repo console), NOT the 32-char project UUID",
			raw,
		)
	}
	return v, nil
}

func newRepoCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "repo",
		Short: "CodeArts Repo (code hosting) operations",
	}
	cmd.AddCommand(newRepoListCmd())
	cmd.AddCommand(newRepoMRCmd())
	cmd.AddCommand(newRepoBranchCmd())
	cmd.AddCommand(newRepoItemCmd())
	cmd.AddCommand(newRepoMemberCmd())
	return cmd
}

// ----------------------- repo member -----------------------

func newRepoMemberCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "member",
		Short: "Repository member operations",
	}
	cmd.AddCommand(newRepoMemberListCmd())
	return cmd
}

type memberListOpts struct {
	repoArg    string
	repoID     int
	search     string
	offset     int
	limit      int
	permission string
	action     string
	dryRun     bool
}

func newRepoMemberListCmd() *cobra.Command {
	o := &memberListOpts{}
	cmd := &cobra.Command{
		Use:   "list <repository_id>",
		Short: "List members of a repository (ListMembers API)",
		Long: `List members of a CodeArts repository.

<repository_id> is the numeric repository ID (int), not a UUID. Omit it
to resolve the repo from the current directory's git remote (cached in
the global config after the first lookup); or get it from
` + "`codearts-cli repo list --project-id <proj>`" + `.

Returned fields include user_id, user_name, user_nick_name, tenant_name,
repository_role_name, and service_license_status (0=stopped, 1=active).

Filter by permission point + action (both enum):
    permission: repository | code | member | branch | tag | mr | label
    action    : per-permission, e.g. code→push/download,
                                  mr→create/update/comment/review/approve/merge/close/reopen,
                                  repository→create/fork/delete/setting,
                                  member/branch/tag/label→create/update/delete

EXAMPLES:
    # List all members
    codearts-cli repo member list 8147520

    # Search by name / nickname / tenant
    codearts-cli repo member list 8147520 --search "zhang"

    # Paginate
    codearts-cli repo member list 8147520 --offset 20 --limit 50

    # Only members with push permission on code
    codearts-cli repo member list 8147520 --permission code --action push

API reference: https://support.huaweicloud.com/api-codeartsrepo/ListMembers.html`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				o.repoArg = args[0]
			}
			return runRepoMemberList(cmd, o)
		},
	}
	cmd.Flags().StringVar(&o.search, "search", "", "Fuzzy match on user_name / nick_name / tenant_name")
	cmd.Flags().IntVar(&o.offset, "offset", 0, "Pagination offset (0-based, 0 = API default)")
	cmd.Flags().IntVar(&o.limit, "limit", 0, "Results per page (1-100, 0 = API default 20)")
	cmd.Flags().StringVar(&o.permission, "permission", "", "Permission point filter (repository|code|member|branch|tag|mr|label)")
	cmd.Flags().StringVar(&o.action, "action", "", "Permission action filter (depends on --permission)")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func runRepoMemberList(cmd *cobra.Command, o *memberListOpts) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if o.repoID, err = resolveRepoID(cfg, o.repoArg); err != nil {
		return err
	}
	if (o.action != "") && (o.permission == "") {
		return fmt.Errorf("--action requires --permission (the action enum is scoped to a permission point)")
	}
	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		q := map[string]interface{}{}
		if o.search != "" {
			q["search"] = o.search
		}
		if o.offset > 0 {
			q["offset"] = o.offset
		}
		if o.limit > 0 {
			q["limit"] = o.limit
		}
		if o.permission != "" {
			q["permission"] = o.permission
		}
		if o.action != "" {
			q["action"] = o.action
		}
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":        "GET",
			"path":          fmt.Sprintf("/v4/repositories/%d/members", o.repoID),
			"repository_id": o.repoID,
			"query":         q,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.ListMembers(context.Background(), o.repoID, &client.ListMembersRequest{
		Search:     o.search,
		Offset:     o.offset,
		Limit:      o.limit,
		Permission: o.permission,
		Action:     o.action,
	})
	if err != nil {
		return err
	}
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

// ----------------------- repo list -----------------------

type repoListOpts struct {
	projectID string
	pageIndex int
	pageSize  int
	search    string
	dryRun    bool
}

func newRepoListCmd() *cobra.Command {
	o := &repoListOpts{}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List repositories in a project (ShowAllRepositoryByTwoProjectId)",
		Long: `List repositories in a CodeArts project.

--project-id is the 32-char project UUID. Omit it to derive the project
from the current directory's git remote.

The response includes each repo's numeric repository_id — use that for
the repo mr (list/show/create/merge/comment) commands.

EXAMPLES:
    # List all repos
    codearts-cli repo list --project-id <proj>

    # Search by name
    codearts-cli repo list --project-id <proj> --search "backend"

    # Paginate
    codearts-cli repo list --project-id <proj> --page-index 2 --page-size 10

API reference: https://support.huaweicloud.com/api-codeartsrepo/ShowAllRepositoryByTwoProjectId.html`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRepoList(cmd, o)
		},
	}
	cmd.Flags().StringVar(&o.projectID, "project-id", "", "CodeArts project UUID (default: derived from the cwd git remote)")
	cmd.Flags().IntVar(&o.pageIndex, "page-index", 0, "Page number (1-based, 0 = API default)")
	cmd.Flags().IntVar(&o.pageSize, "page-size", 0, "Results per page (1-100, 0 = API default 20)")
	cmd.Flags().StringVar(&o.search, "search", "", "Search by repo name or creator name")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func runRepoList(cmd *cobra.Command, o *repoListOpts) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	projectID, err := resolveProjectID(cfg, o.projectID)
	if err != nil {
		return err
	}
	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		q := map[string]interface{}{}
		if o.pageIndex > 0 {
			q["page_index"] = o.pageIndex
		}
		if o.pageSize > 0 {
			q["page_size"] = o.pageSize
		}
		if o.search != "" {
			q["search"] = o.search
		}
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":     "GET",
			"path":       fmt.Sprintf("/v2/projects/%s/repositories", projectID),
			"project_id": projectID,
			"query":      q,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.ListRepositories(context.Background(), projectID, o.pageIndex, o.pageSize, o.search)
	if err != nil {
		return err
	}
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

func newRepoMRCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mr",
		Short: "Merge request operations",
	}
	cmd.AddCommand(newRepoMRListCmd())
	cmd.AddCommand(newRepoMRShowCmd())
	cmd.AddCommand(newRepoMRCreateCmd())
	cmd.AddCommand(newRepoMRMergeCmd())
	cmd.AddCommand(newRepoMRUpdateCmd())
	cmd.AddCommand(newRepoMRStateCmd("close"))
	cmd.AddCommand(newRepoMRStateCmd("reopen"))
	cmd.AddCommand(newRepoMRResourceCmd("changes", "GET", "/changes", "List merge request changes", false))
	cmd.AddCommand(newRepoMRResourceCmd("commits", "GET", "/commits", "List merge request commits", false))
	cmd.AddCommand(newRepoMRResourceCmd("ci", "GET", "/actual-head-pipeline", "Show the latest pipeline for a merge request", false))
	cmd.AddCommand(newRepoMRResourceCmd("approve", "PUT", "/approval", "Submit or pass merge request approval", true))
	cmd.AddCommand(newRepoMRResourceCmd("review", "PUT", "/approval-review", "Submit merge request review", true))
	cmd.AddCommand(newRepoMRCommentCmd())
	return cmd
}

// ----------------------- repo mr list -----------------------

type mrListOpts struct {
	repoArg      string
	repoID       int
	state        string
	search       string
	authorID     string
	sourceBranch string
	targetBranch string
	orderBy      string
	sort         string
	offset       int
	limit        int
	dryRun       bool
}

func newRepoMRListCmd() *cobra.Command {
	o := &mrListOpts{}
	cmd := &cobra.Command{
		Use:   "list <repository_id>",
		Short: "List merge requests of a repository (ListRepositoryMergeRequests)",
		Long: `List the merge requests of a repository.

<repository_id> is the numeric repository ID (int), not a UUID. Omit it to
resolve the repo from the current directory's git remote. The returned "iid"
is what the per-MR commands (repo mr show / repo mr merge / repo mr comment) expect.

Simplest usage (inside a CodeArts repo working tree):
    codearts-cli repo mr list

    # or with an explicit id
    codearts-cli repo mr list 12345

Filter / paginate:
    codearts-cli repo mr list 12345 \
      --state opened --target main --sort desc --limit 50

API reference: https://support.huaweicloud.com/api-codeartsrepo/ListRepositoryMergeRequests.html`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				o.repoArg = args[0]
			}
			return runMRList(cmd, o)
		},
	}
	cmd.Flags().StringVar(&o.state, "state", "", "Filter by state: all | opened | closed | merged (API default all)")
	cmd.Flags().StringVar(&o.search, "search", "", "Keyword in MR title/description")
	cmd.Flags().StringVar(&o.authorID, "author-id", "", "Filter by creator user id(s) (comma-separated)")
	cmd.Flags().StringVar(&o.sourceBranch, "source", "", "Filter by source_branch")
	cmd.Flags().StringVar(&o.targetBranch, "target", "", "Filter by target_branch")
	cmd.Flags().StringVar(&o.orderBy, "order-by", "", "Sort field: created_at | updated_at (API default created_at)")
	cmd.Flags().StringVar(&o.sort, "sort", "", "Sort direction: asc | desc (API default desc)")
	cmd.Flags().IntVar(&o.offset, "offset", 0, "Pagination offset (0 = API default)")
	cmd.Flags().IntVar(&o.limit, "limit", 0, "Page size, 1-100 (0 = API default of 20)")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func runMRList(cmd *cobra.Command, o *mrListOpts) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if o.repoID, err = resolveRepoID(cfg, o.repoArg); err != nil {
		return err
	}

	if o.dryRun {
		q := map[string]interface{}{}
		if o.state != "" {
			q["state"] = o.state
		}
		if o.search != "" {
			q["search"] = o.search
		}
		if o.authorID != "" {
			q["author_id"] = o.authorID
		}
		if o.sourceBranch != "" {
			q["source_branch"] = o.sourceBranch
		}
		if o.targetBranch != "" {
			q["target_branch"] = o.targetBranch
		}
		if o.orderBy != "" {
			q["order_by"] = o.orderBy
		}
		if o.sort != "" {
			q["sort"] = o.sort
		}
		if o.offset > 0 {
			q["offset"] = o.offset
		}
		if o.limit > 0 {
			q["limit"] = o.limit
		}
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":        "GET",
			"path":          fmt.Sprintf("/v4/repositories/%d/merge-requests", o.repoID),
			"repository_id": o.repoID,
			"query":         q,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.ListRepositoryMergeRequests(context.Background(), o.repoID, &client.ListMRsOptions{
		State:        o.state,
		Search:       o.search,
		AuthorID:     o.authorID,
		SourceBranch: o.sourceBranch,
		TargetBranch: o.targetBranch,
		OrderBy:      o.orderBy,
		Sort:         o.sort,
		Offset:       o.offset,
		Limit:        o.limit,
	})
	if err != nil {
		return err
	}
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

// ----------------------- repo mr show -----------------------

func newRepoMRShowCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "show [repository_id] <merge_request_iid>",
		Short: "Show a merge request's detail (ShowMergeRequestDetail)",
		Long: `Show the detail of a single merge request.

<merge_request_iid> is a positive integer. [repository_id] is optional —
omit it to resolve the repo from the current directory's git remote.

    codearts-cli repo mr show 7            # inside a repo working tree
    codearts-cli repo mr show 12345 7      # explicit repo id

API reference: https://support.huaweicloud.com/api-codeartsrepo/ShowMergeRequestDetail.html`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args)
			if err != nil {
				return err
			}
			cfg, err := core.Load()
			if err != nil {
				return err
			}
			if err := cfg.Validate(); err != nil {
				return err
			}
			repoID, err := resolveRepoID(cfg, repoArg)
			if err != nil {
				return err
			}
			if dryRun {
				output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
				output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
					"method":            "GET",
					"path":              fmt.Sprintf("/v4/repositories/%d/merge-requests/%d", repoID, iid),
					"repository_id":     repoID,
					"merge_request_iid": iid,
				})
				return nil
			}
			cli, err := client.New(cfg)
			if err != nil {
				return err
			}
			resp, err := cli.ShowMergeRequestDetail(context.Background(), repoID, iid)
			if err != nil {
				return err
			}
			output.PrintJSON(cmd.OutOrStdout(), resp)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

// ----------------------- repo mr comment (parent) -----------------------

func newRepoMRCommentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "comment",
		Short: "Merge-request review discussion operations",
	}
	cmd.AddCommand(newRepoMRCommentListCmd())
	cmd.AddCommand(newRepoMRCommentAddCmd())
	cmd.AddCommand(newRepoMRCommentUpdateCmd())
	cmd.AddCommand(newRepoMRCommentDeleteCmd())
	return cmd
}

// ----------------------- repo mr create -----------------------

type mrCreateOpts struct {
	repoArg              string
	repoID               int
	title                string
	sourceBranch         string
	targetBranch         string
	description          string
	targetRepoID         int
	reviewerIDs          string
	assigneeIDs          string
	approvalReviewerIDs  string
	approvalApproversIDs string
	milestoneID          int
	forceRemoveSource    bool
	squash               bool
	squashCommitMessage  string
	workItemIDs          []string
	onlyAssigneeMerge    bool
	bodyJSON             string
	bodyFile             string
	dryRun               bool
}

func newRepoMRCreateCmd() *cobra.Command {
	o := &mrCreateOpts{}
	cmd := &cobra.Command{
		Use:   "create [repository_id]",
		Short: "Create a merge request (CreateMergeRequest API)",
		Long: `Create a merge request on a repository.

[repository_id] is optional — omit it to resolve the repo from the
current directory's git remote.

Minimum (inside a repo working tree):
    codearts-cli repo mr create \
      --title "feat: my change" \
      --source feat/x --target main

Advanced (reviewers / approvers / squash / work items):
    codearts-cli repo mr create 12345 \
      --title "..." --source feat/x --target main \
      --reviewers "user_id_a,user_id_b" \
      --assignees "user_id_c" \
      --squash --force-remove-source \
      --work-item 1251275102548402177

Or pass the whole JSON body:
    codearts-cli repo mr create 12345 --body-file mr.json

API reference: https://support.huaweicloud.com/api-codeartsrepo/CreateMergeRequest.html`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				o.repoArg = args[0]
			}
			return runMRCreate(cmd, o)
		},
	}
	cmd.Flags().StringVar(&o.title, "title", "", "MR title (required)")
	cmd.Flags().StringVar(&o.sourceBranch, "source", "", "source_branch (required)")
	cmd.Flags().StringVar(&o.targetBranch, "target", "", "target_branch (required)")
	cmd.Flags().StringVar(&o.description, "description", "", "MR description")
	cmd.Flags().IntVar(&o.targetRepoID, "target-repo-id", 0, "target_repository_id (cross-repo MR)")
	cmd.Flags().StringVar(&o.reviewerIDs, "reviewers", "", "Comma-separated reviewer user_ids")
	cmd.Flags().StringVar(&o.assigneeIDs, "assignees", "", "Comma-separated assignee user_ids")
	cmd.Flags().StringVar(&o.approvalReviewerIDs, "approval-reviewers", "", "Comma-separated approval reviewer user_ids")
	cmd.Flags().StringVar(&o.approvalApproversIDs, "approval-approvers", "", "Comma-separated approver user_ids")
	cmd.Flags().IntVar(&o.milestoneID, "milestone-id", 0, "milestone_id")
	cmd.Flags().BoolVar(&o.forceRemoveSource, "force-remove-source", false, "Auto-delete source branch on merge")
	cmd.Flags().BoolVar(&o.squash, "squash", false, "Squash commits on merge")
	cmd.Flags().StringVar(&o.squashCommitMessage, "squash-message", "", "Squash commit message (only with --squash)")
	cmd.Flags().StringSliceVar(&o.workItemIDs, "work-item", nil, "Associated work item id (repeatable; comma-separated also works)")
	cmd.Flags().BoolVar(&o.onlyAssigneeMerge, "only-assignee-merge", false, "Restrict merge to assignees only")
	cmd.Flags().StringVar(&o.bodyJSON, "body-json", "", "Full JSON body (overrides flag-based fields)")
	cmd.Flags().StringVar(&o.bodyFile, "body-file", "", "Path to a JSON file for the full body")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func runMRCreate(cmd *cobra.Command, o *mrCreateOpts) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if o.repoID, err = resolveRepoID(cfg, o.repoArg); err != nil {
		return err
	}

	var body interface{}
	rawBody, err := FirstNonEmpty("--body-json", o.bodyJSON, "--body-file", o.bodyFile)
	if err != nil {
		return err
	}
	if rawBody != "" {
		m := map[string]interface{}{}
		if err := json.Unmarshal([]byte(rawBody), &m); err != nil {
			return fmt.Errorf("parse body JSON: %w", err)
		}
		body = m
	} else {
		if o.title == "" || o.sourceBranch == "" || o.targetBranch == "" {
			return fmt.Errorf("--title, --source and --target are all required (or pass --body-json / --body-file)")
		}
		// Flatten repeatable / comma-separated --work-item into a single
		// flat slice, matching the behavior of `issue batch-update --id`.
		var flatItems []string
		for _, entry := range o.workItemIDs {
			for _, s := range strings.Split(entry, ",") {
				if v := strings.TrimSpace(s); v != "" {
					flatItems = append(flatItems, v)
				}
			}
		}
		body = &client.CreateMRRequest{
			Title:                   o.title,
			SourceBranch:            o.sourceBranch,
			TargetBranch:            o.targetBranch,
			Description:             o.description,
			TargetRepositoryID:      o.targetRepoID,
			ReviewerIDs:             o.reviewerIDs,
			AssigneeIDs:             o.assigneeIDs,
			ApprovalReviewerIDs:     o.approvalReviewerIDs,
			ApprovalApproversIDs:    o.approvalApproversIDs,
			MilestoneID:             o.milestoneID,
			ForceRemoveSourceBranch: o.forceRemoveSource,
			Squash:                  o.squash,
			SquashCommitMessage:     o.squashCommitMessage,
			WorkItemIDs:             flatItems,
			OnlyAssigneeCanMerge:    o.onlyAssigneeMerge,
		}
	}

	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":        "POST",
			"path":          fmt.Sprintf("/v4/repositories/%d/merge-requests", o.repoID),
			"repository_id": o.repoID,
			"body":          body,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.CreateMergeRequest(context.Background(), o.repoID, body)
	if err != nil {
		return err
	}
	output.Successf(cmd.ErrOrStderr(), "Merge request created on repo %d", o.repoID)
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

// ----------------------- repo mr merge -----------------------

type mrMergeOpts struct {
	repoArg             string
	repoID              int
	mrIID               int
	squash              bool
	squashCommitMessage string
	forceMerge          bool
	dryRun              bool
}

func newRepoMRMergeCmd() *cobra.Command {
	o := &mrMergeOpts{}
	cmd := &cobra.Command{
		Use:   "merge [repository_id] <merge_request_iid>",
		Short: "Merge a merge request (MergeMergeRequest API)",
		Long: `Merge a merge request.

<merge_request_iid> is a positive integer. [repository_id] is optional —
omit it to resolve the repo from the current directory's git remote.

    codearts-cli repo mr merge 7            # inside a repo working tree
    codearts-cli repo mr merge 12345 7      # explicit repo id
    codearts-cli repo mr merge 7 --squash --squash-message "feat: combined changes"

API reference: https://support.huaweicloud.com/api-codeartsrepo/MergeMergeRequest.html`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args)
			if err != nil {
				return err
			}
			o.repoArg = repoArg
			o.mrIID = iid
			return runMRMerge(cmd, o)
		},
	}
	cmd.Flags().BoolVar(&o.squash, "squash", false, "Squash commits when merging")
	cmd.Flags().StringVar(&o.squashCommitMessage, "squash-message", "", "Squash commit message (only with --squash)")
	cmd.Flags().BoolVar(&o.forceMerge, "force-merge", false, "Force merge even when merge conditions are not met (requires permission)")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func runMRMerge(cmd *cobra.Command, o *mrMergeOpts) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if o.repoID, err = resolveRepoID(cfg, o.repoArg); err != nil {
		return err
	}
	if o.squashCommitMessage != "" && !o.squash {
		return fmt.Errorf("--squash-message requires --squash")
	}
	body := &client.MergeMRRequest{
		Squash:              o.squash,
		SquashCommitMessage: o.squashCommitMessage,
		ForceMerge:          o.forceMerge,
	}
	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":            "PUT",
			"path":              fmt.Sprintf("/v4/repositories/%d/merge-requests/%d/merge", o.repoID, o.mrIID),
			"repository_id":     o.repoID,
			"merge_request_iid": o.mrIID,
			"body":              body,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.MergeMergeRequest(context.Background(), o.repoID, o.mrIID, body)
	if err != nil {
		return err
	}
	output.Successf(cmd.ErrOrStderr(), "Merge request !%d merged on repo %d", o.mrIID, o.repoID)
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

// ----------------------- repo mr update / close / reopen -----------------------

type mrUpdateOpts struct {
	repoArg             string
	repoID              int
	mrIID               int
	title               string
	description         string
	stateEvent          string
	forceRemoveSource   string
	squash              string
	squashCommitMessage string
	onlyAssigneeMerge   string
	dryRun              bool
}

func newRepoMRUpdateCmd() *cobra.Command {
	o := &mrUpdateOpts{}
	cmd := &cobra.Command{
		Use:   "update [repository_id] <merge_request_iid>",
		Short: "Update a merge request (UpdateMergeRequest API)",
		Long: `Update a merge request's title, description, settings, or state.

At least one update flag is required. Boolean settings accept true or false.

    codearts-cli repo mr update 12345 7 --title "feat: revised" --description "New description"
    codearts-cli repo mr update 7 --force-remove-source=false --squash=true
    codearts-cli repo mr update 7 --only-assignee-merge=true

API reference: https://support.huaweicloud.com/api-codeartsrepo/UpdateMergeRequest.html`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args)
			if err != nil {
				return err
			}
			o.repoArg = repoArg
			o.mrIID = iid
			return runMRUpdate(cmd, o, "")
		},
	}
	cmd.Flags().StringVar(&o.title, "title", "", "New MR title")
	cmd.Flags().StringVar(&o.description, "description", "", "New MR description")
	cmd.Flags().StringVar(&o.stateEvent, "state-event", "", "State transition: close | reopen")
	cmd.Flags().StringVar(&o.forceRemoveSource, "force-remove-source", "", "Delete source branch after merge: true | false")
	cmd.Flags().StringVar(&o.squash, "squash", "", "Squash commits on merge: true | false")
	cmd.Flags().StringVar(&o.squashCommitMessage, "squash-message", "", "Squash commit message")
	cmd.Flags().StringVar(&o.onlyAssigneeMerge, "only-assignee-merge", "", "Restrict merge to assignees: true | false")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func newRepoMRStateCmd(state string) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   state + " [repository_id] <merge_request_iid>",
		Short: strings.ToUpper(state[:1]) + state[1:] + " a merge request",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args)
			if err != nil {
				return err
			}
			o := &mrUpdateOpts{repoArg: repoArg, mrIID: iid, dryRun: dryRun}
			return runMRUpdate(cmd, o, state)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func optionalBoolFlag(cmd *cobra.Command, name, value string) (*bool, error) {
	if !cmd.Flags().Changed(name) {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil, fmt.Errorf("--%s must be true or false", name)
	}
	return &parsed, nil
}

func runMRUpdate(cmd *cobra.Command, o *mrUpdateOpts, state string) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if o.repoID, err = resolveRepoID(cfg, o.repoArg); err != nil {
		return err
	}
	body := &client.UpdateMRRequest{}
	if state != "" {
		body.StateEvent = &state
	} else {
		if cmd.Flags().Changed("title") {
			if strings.TrimSpace(o.title) == "" {
				return fmt.Errorf("--title cannot be empty")
			}
			body.Title = &o.title
		}
		if cmd.Flags().Changed("description") {
			body.Description = &o.description
		}
		if cmd.Flags().Changed("state-event") {
			if o.stateEvent != "close" && o.stateEvent != "reopen" {
				return fmt.Errorf("--state-event must be close or reopen")
			}
			body.StateEvent = &o.stateEvent
		}
		if body.ForceRemoveSourceBranch, err = optionalBoolFlag(cmd, "force-remove-source", o.forceRemoveSource); err != nil {
			return err
		}
		if body.Squash, err = optionalBoolFlag(cmd, "squash", o.squash); err != nil {
			return err
		}
		if cmd.Flags().Changed("squash-message") {
			body.SquashCommitMessage = &o.squashCommitMessage
		}
		if body.OnlyAssigneeCanMerge, err = optionalBoolFlag(cmd, "only-assignee-merge", o.onlyAssigneeMerge); err != nil {
			return err
		}
		if body.Title == nil && body.Description == nil && body.StateEvent == nil &&
			body.ForceRemoveSourceBranch == nil && body.Squash == nil &&
			body.SquashCommitMessage == nil && body.OnlyAssigneeCanMerge == nil {
			return fmt.Errorf("at least one update flag is required")
		}
	}
	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":            "PUT",
			"path":              fmt.Sprintf("/v4/repositories/%d/merge-requests/%d", o.repoID, o.mrIID),
			"repository_id":     o.repoID,
			"merge_request_iid": o.mrIID,
			"body":              body,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.UpdateMergeRequest(context.Background(), o.repoID, o.mrIID, body)
	if err != nil {
		return err
	}
	output.Successf(cmd.ErrOrStderr(), "Merge request !%d updated on repo %d", o.mrIID, o.repoID)
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

// ----------------------- repo mr comment -----------------------

type mrCommentOpts struct {
	repoArg    string
	repoID     int
	mrIID      int
	body       string
	severity   string
	assigneeID string
	categories string
	modules    string
	proposerID string
	lineTypes  string
	bodyFile   string
	bodyJSON   string
	dryRun     bool
}

func newRepoMRCommentAddCmd() *cobra.Command {
	o := &mrCommentOpts{}
	cmd := &cobra.Command{
		Use:   "add [repository_id] <merge_request_iid>",
		Short: "Post a review discussion on a merge request (CreateMergeRequestDiscussion)",
		Long: `Create a merge-request discussion (i.e. a code review comment).

<merge_request_iid> is a positive integer. [repository_id] is optional —
omit it to resolve the repo from the current directory's git remote.

Simplest usage:
    codearts-cli repo mr comment add 7 --body "Please add a unit test here"

For line-level comments or richer review metadata (position, review_categories,
etc.), pass --body-file with the full JSON.

API reference: https://support.huaweicloud.com/api-codeartsrepo/CreateMergeRequestDiscussion.html`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args)
			if err != nil {
				return err
			}
			o.repoArg = repoArg
			o.mrIID = iid
			return runMRComment(cmd, o)
		},
	}
	cmd.Flags().StringVar(&o.body, "body", "", "Comment content")
	cmd.Flags().StringVar(&o.severity, "severity", "", "suggestion | minor | major | fatal")
	cmd.Flags().StringVar(&o.assigneeID, "assignee-id", "", "Assignee user ID (optional)")
	cmd.Flags().StringVar(&o.categories, "review-categories", "", "Review categories (optional)")
	cmd.Flags().StringVar(&o.modules, "review-modules", "", "Review modules (optional)")
	cmd.Flags().StringVar(&o.proposerID, "proposer-id", "", "Reviewer ID (optional)")
	cmd.Flags().StringVar(&o.lineTypes, "line-types", "", "Line type (optional; for line-level comments use --body-file)")
	cmd.Flags().StringVar(&o.bodyJSON, "body-json", "", "Full JSON body (overrides flag-based fields)")
	cmd.Flags().StringVar(&o.bodyFile, "body-file", "", "Path to a JSON file for the full body")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func runMRComment(cmd *cobra.Command, o *mrCommentOpts) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if o.repoID, err = resolveRepoID(cfg, o.repoArg); err != nil {
		return err
	}

	var body interface{}
	rawBody, err := FirstNonEmpty("--body-json", o.bodyJSON, "--body-file", o.bodyFile)
	if err != nil {
		return err
	}
	if rawBody != "" {
		m := map[string]interface{}{}
		if err := json.Unmarshal([]byte(rawBody), &m); err != nil {
			return fmt.Errorf("parse body JSON: %w", err)
		}
		body = m
	} else {
		if o.body == "" {
			return fmt.Errorf("--body is required (or pass --body-json / --body-file)")
		}
		body = &client.CreateMRDiscussionRequest{
			Body:             o.body,
			Severity:         o.severity,
			AssigneeID:       o.assigneeID,
			ReviewCategories: o.categories,
			ReviewModules:    o.modules,
			ProposerID:       o.proposerID,
			LineTypes:        o.lineTypes,
		}
	}

	if o.dryRun {
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":            "POST",
			"path":              fmt.Sprintf("/v4/repositories/%d/merge-requests/%d/discussions", o.repoID, o.mrIID),
			"repository_id":     o.repoID,
			"merge_request_iid": o.mrIID,
			"body":              body,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.CreateMergeRequestDiscussion(context.Background(), o.repoID, o.mrIID, body)
	if err != nil {
		return err
	}
	output.Successf(cmd.ErrOrStderr(), "Discussion posted on MR !%d (repo %d)", o.mrIID, o.repoID)
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}

// ----------------------- repo mr comment list -----------------------

type mrCommentListOpts struct {
	repoArg    string
	repoID     int
	mrIID      int
	unresolved string // "" | "true" | "false"
	authorID   int
	sort       string // "" | "asc" | "desc"
	offset     int
	limit      int
	dryRun     bool
}

func newRepoMRCommentListCmd() *cobra.Command {
	o := &mrCommentListOpts{}
	cmd := &cobra.Command{
		Use:   "list [repository_id] <merge_request_iid>",
		Short: "List review discussions on a merge request (ListMergeRequestDiscussions)",
		Long: `List the review discussions (code review comments) on a merge request.

<merge_request_iid> is a positive integer. [repository_id] is optional —
omit it to resolve the repo from the current directory's git remote.

Simplest usage:
    codearts-cli repo mr comment list 7

Filter / paginate:
    codearts-cli repo mr comment list 7 \
      --unresolved true --sort desc --limit 50

API reference: https://support.huaweicloud.com/api-codeartsrepo/ListMergeRequestDiscussions.html`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoArg, iid, err := splitRepoIIDArgs(args)
			if err != nil {
				return err
			}
			o.repoArg = repoArg
			o.mrIID = iid
			return runMRCommentList(cmd, o)
		},
	}
	cmd.Flags().StringVar(&o.unresolved, "unresolved", "", "Filter by resolution: true (unresolved only) | false (resolved only); omit for all")
	cmd.Flags().IntVar(&o.authorID, "author-id", 0, "Filter by author user id (0 = no filter)")
	cmd.Flags().StringVar(&o.sort, "sort", "", "Sort by creation time: asc | desc; omit to let the API decide")
	cmd.Flags().IntVar(&o.offset, "offset", 0, "Pagination offset (0 = API default)")
	cmd.Flags().IntVar(&o.limit, "limit", 0, "Page size, 1-100 (0 = API default of 20)")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Print the resolved request and exit")
	return cmd
}

func runMRCommentList(cmd *cobra.Command, o *mrCommentListOpts) error {
	cfg, err := core.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if o.repoID, err = resolveRepoID(cfg, o.repoArg); err != nil {
		return err
	}

	if o.dryRun {
		q := map[string]interface{}{}
		if o.unresolved != "" {
			q["unresolved"] = o.unresolved
		}
		if o.authorID > 0 {
			q["author_id"] = o.authorID
		}
		if o.sort != "" {
			q["sort"] = o.sort
		}
		if o.offset > 0 {
			q["offset"] = o.offset
		}
		if o.limit > 0 {
			q["limit"] = o.limit
		}
		output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
		output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
			"method":            "GET",
			"path":              fmt.Sprintf("/v4/repositories/%d/merge-requests/%d/discussions", o.repoID, o.mrIID),
			"repository_id":     o.repoID,
			"merge_request_iid": o.mrIID,
			"query":             q,
		})
		return nil
	}
	cli, err := client.New(cfg)
	if err != nil {
		return err
	}
	resp, err := cli.ListMergeRequestDiscussions(context.Background(), o.repoID, o.mrIID, &client.ListMRDiscussionsOptions{
		Unresolved: o.unresolved,
		AuthorID:   o.authorID,
		Sort:       o.sort,
		Offset:     o.offset,
		Limit:      o.limit,
	})
	if err != nil {
		return err
	}
	output.PrintJSON(cmd.OutOrStdout(), resp)
	return nil
}
