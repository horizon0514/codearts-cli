package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/horizon0514/codearts-cli/internal/client"
	"github.com/horizon0514/codearts-cli/internal/core"
	"github.com/horizon0514/codearts-cli/internal/output"
)

func newIssueAttachmentCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "attachment", Short: "Work-item attachment operations"}
	var dryRun bool
	upload := &cobra.Command{
		Use: "upload <issue_id> <file>", Short: "Upload a file and attach it to a work item", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return err
			}
			if cfg.ProjectID == "" {
				return fmt.Errorf("configured projectId is required")
			}
			file, err := os.Open(args[1])
			if err != nil {
				return err
			}
			defer file.Close()
			info, err := file.Stat()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("attachment must be a non-empty regular file")
			}
			if dryRun {
				output.DryRunf(cmd.ErrOrStderr(), "request preview (not sent)")
				output.PrintJSON(cmd.OutOrStdout(), map[string]interface{}{
					"method": "POST", "path": fmt.Sprintf("/v1/ipdprojectservice/projects/%s/issues/%s/attachments/upload", cfg.ProjectID, args[0]),
					"content_type": "multipart/form-data", "file": args[1],
				})
				return nil
			}
			cli, err := client.New(cfg)
			if err != nil {
				return err
			}
			resp, err := cli.UploadIssueAttachment(context.Background(), cfg.ProjectID, args[0], file)
			if err != nil {
				return err
			}
			output.PrintJSON(cmd.OutOrStdout(), resp)
			return nil
		},
	}
	upload.Flags().BoolVar(&dryRun, "dry-run", false, "Print the resolved request and exit")
	cmd.AddCommand(upload)
	return cmd
}
