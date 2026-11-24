# CodeArts capability guide

All commands print JSON and support `--dry-run`. Commands with `{repo_id}` also accept an omitted repository ID inside a CodeArts working tree.

## Signed API escape hatch

```bash
codearts-cli api GET /v4/repositories/123/merge-requests/173/changes
codearts-cli api GET /v4/repositories/123/branches --service repo --query 'search=feature/x'
codearts-cli api PUT /v4/repositories/123/merge-requests/173/merge --body '{"squash":true}'
```

Services: `repo`, `pipeline`, `issue`, `build`, `deploy`, `artifact`. Only fixed Huawei service endpoints are signed; arbitrary URLs are rejected.

## Merge requests

```bash
codearts-cli repo mr changes 123 173
codearts-cli repo mr commits 123 173
codearts-cli repo mr ci 123 173
codearts-cli repo mr update 123 173 --title 'Title' --description 'Description'
codearts-cli repo mr merge 123 173 --squash --squash-message 'Combined'
codearts-cli repo mr close 123 173
codearts-cli repo mr approve 123 173 --body '{"action_type":"approve","approver_comment":"LGTM"}'
codearts-cli repo mr review 123 173 --body '{"action_type":"submit","approver_comment":"Reviewed"}'
codearts-cli repo mr comment update 123 173 DISCUSSION_ID --text 'Updated'
codearts-cli repo mr comment delete 123 173 DISCUSSION_ID NOTE_ID
```

The official merge API accepts `squash`, `squash_commit_message`, and `force_merge`; it has no separate auto-merge parameter. MR deletion is not offered by the v4 API; use `close`.

## Branches and work-item code links

```bash
codearts-cli repo branch list 123
codearts-cli repo branch show 123 --name main
codearts-cli repo branch create 123 --name feature/x --ref main
codearts-cli repo branch delete 123 --name feature/x
codearts-cli repo item commits WORK_ITEM_ID
```

`branch show` returns the remote branch commit for pre-push SHA checks. Work-item commit queries use the configured `projectId`, or `--project-id`.

## Pipelines, deployments, and artifacts

```bash
codearts-cli pipeline runs PIPELINE_ID --branch feature/x --jobs
codearts-cli pipeline runs PIPELINE_ID --commit SHA
codearts-cli pipeline runs PIPELINE_ID --mr 173
codearts-cli pipeline show PIPELINE_ID
codearts-cli deploy list
codearts-cli deploy run TASK_ID
codearts-cli deploy history TASK_ID
codearts-cli artifact versions
codearts-cli artifact latest --query 'name=package'
```

These commands use configured `projectId` unless `--project-id` is supplied.

## Attachments

```bash
codearts-cli issue attachment upload ISSUE_ID ./report.pdf
```
