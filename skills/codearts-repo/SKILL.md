---
name: codearts-repo
version: 0.1.3
description: "CodeArts 代码托管：查询仓库列表（ListRepositories）、查询/创建/修改/合入/关闭合并请求（ListRepositoryMergeRequests / ShowMergeRequestDetail / CreateMergeRequest / UpdateMergeRequest / MergeMergeRequest）、查询/创建 MR 检视意见（ListMergeRequestDiscussions / CreateMergeRequestDiscussion）、查询仓库成员（ListMembers）。当用户需要查看仓库、查/建/改/合入/关闭 MR、查/发代码评审意见或查询仓库成员时使用。"
metadata:
  category: "devops"
  requires:
    bins: ["codearts-cli"]
  cliHelp: "codearts-cli repo --help"
---

# codearts-repo (v1)

**CRITICAL — 开始前 MUST 先用 Read 工具读取 [`../codearts-shared/SKILL.md`](../codearts-shared/SKILL.md) 了解配置与认证。**

CodeArts 代码托管模块。

### 免参数：在 repo 目录下自动定位

**在一个 CodeArts Repo 克隆的仓库目录下操作时，`--project-id` 和 `<repository_id>` 都可省略**——CLI 会读取 `git remote get-url origin`，从 URL 里解析出 region + project-id，再查一次（并缓存到全局 config 的 `repos` 映射）得到数字 repo-id。之后同一 repo 直接读缓存。

```bash
# 在 repo 工作目录里，全部免参数：
codearts-cli repo mr list
codearts-cli repo mr show <mr_iid>
codearts-cli repo member list
```

- CodeArts remote URL 形如 `git@codehub.devcloud.<region>.huaweicloud.com:<projectId>/<group>/<repo>.git`（ssh）或 `https://.../<projectId>/<group>/<repo>.git`（https）。
- URL 里的 **region** 也会被采用来签名，所以跨 region 的多个 repo 无需改 config 就能操作。
- 不在 CodeArts repo 目录、或想指定别的 repo 时，仍可显式传 `--project-id <uuid>` / `<repository_id>`（显式值优先）。
- 缓存过期（repo 删除重建导致 id 变）时，删掉 `~/.codearts-cli/config.json` 里对应 `repos` 条目重新解析即可。

## 命令

### repo list

查询项目下的仓库列表。`--project-id` 可省略（在 repo 目录下自动从 git remote 推导）。

```bash
# 在 repo 目录里免参数
codearts-cli repo list

# 或显式指定项目
codearts-cli repo list --project-id <project_uuid>

# 按名称搜索
codearts-cli repo list --project-id <project_uuid> --search "backend"

# 分页
codearts-cli repo list --project-id <project_uuid> --page-index 2 --page-size 10
```

**API 参考**: [ShowAllRepositoryByTwoProjectId](https://support.huaweicloud.com/api-codeartsrepo/ShowAllRepositoryByTwoProjectId.html)

| Flag | 说明 |
| --- | --- |
| `--project-id` | 项目 UUID（省略时从 cwd git remote 推导） |
| `--search` | 按仓库名或创建人名搜索 |
| `--page-index` | 页码（1-based，0 = 默认第 1 页） |
| `--page-size` | 每页条数（1-100，默认 20） |
| `--dry-run` | 预览请求 |

**返回值**：`result.repositories` 数组，每条包含 `repository_id`（**整数**，用于 MR 操作）、`repository_name`、`ssh_url`、`https_url`、`web_url`。

> **关键**：`repo list` 返回的 `repository_id` 就是 `repo mr list/show/create/update/merge/close/reopen/comment` 需要的参数。

## 重要：repository_id 是整数

`<repository_id>` 在 repo 目录下可省略（自动解析，见上）。**显式传入时**必须是**正整数**（如 `8147520`），**不是** 32 位 UUID。

- UUID 格式（如 `759278abbfb14b098eeddc548741f38b`）是 **project_id**，不是 repo_id
- 获取 repo_id：运行 `codearts-cli repo list --project-id <proj>`，或 CodeArts Repo 控制台 → 仓库设置 → 仓库 ID（数字）

CLI 会**严格校验**：传入 UUID 会直接报错（不会静默截断）。

## 命令

### repo mr list

查询仓库的合并请求列表。返回的 `iid` 用于 `repo mr show` / `repo mr merge` / `repo mr comment` 子命令。

```bash
# 默认按创建时间倒序
codearts-cli repo mr list <repo_id>

# 过滤 + 分页
codearts-cli repo mr list <repo_id> --state opened --target main --sort desc --limit 50
```

**API 参考**: [ListRepositoryMergeRequests](https://support.huaweicloud.com/api-codeartsrepo/ListRepositoryMergeRequests.html)

| Flag | 说明 |
| --- | --- |
| `--state` | `all` / `opened` / `closed` / `merged`（默认 all） |
| `--search` | 标题 / 描述关键字 |
| `--author-id` | 按创建人 user_id 过滤（逗号分隔） |
| `--source` / `--target` | 按源 / 目标分支过滤 |
| `--order-by` | 排序字段：`created_at` / `updated_at`（默认 created_at） |
| `--sort` | 排序方向：`asc` / `desc`（默认 desc） |
| `--offset` / `--limit` | 分页（limit 1-100，默认 20） |
| `--dry-run` | 预览请求 |

**返回值**：MR DTO 数组，每条含 `iid`（MR 编号）、`title`、`state`、`source_branch` / `target_branch`、`author`、`notes`（评论数）等。

### repo mr show

查询单个合并请求的详情。

```bash
codearts-cli repo mr show <repo_id> <mr_iid>
```

**API 参考**: [ShowMergeRequestDetail](https://support.huaweicloud.com/api-codeartsrepo/ShowMergeRequestDetail.html)

### repo mr create

创建合并请求。

```bash
# 最简
codearts-cli repo mr create <repo_id> \
  --title "feat: 接入 codearts-cli" \
  --source feat/cli --target main

# 带评审人 / squash / 关联工作项
codearts-cli repo mr create <repo_id> \
  --title "feat: x" --source feat/x --target main \
  --reviewers "uid-a,uid-b" --assignees "uid-c" \
  --squash --squash-message "feat: squashed" \
  --force-remove-source \
  --work-item 1251275102548402177

# 完整 body
codearts-cli repo mr create <repo_id> --body-file mr.json
```

**API 参考**: [CreateMergeRequest](https://support.huaweicloud.com/api-codeartsrepo/CreateMergeRequest.html)

| Flag | 说明 |
| --- | --- |
| `--title`（必填*） | MR 标题 |
| `--source`（必填*） | 源分支 |
| `--target`（必填*） | 目标分支 |
| `--description` | MR 描述 |
| `--reviewers` | 评审人 user_id 逗号分隔 |
| `--assignees` | 指派人 user_id 逗号分隔 |
| `--approval-reviewers` | 审批评审人 |
| `--approval-approvers` | 审批人 |
| `--work-item` | 关联工作项 ID（可重复或逗号分隔） |
| `--milestone-id` | 里程碑 ID |
| `--squash` / `--squash-message` | 合并时 squash commits |
| `--force-remove-source` | 合并后自动删除源分支 |
| `--only-assignee-merge` | 仅允许指派人合入 |
| `--target-repo-id` | 跨仓库 MR 的目标仓库 ID |
| `--body-json` / `--body-file` | 完整 JSON body |
| `--dry-run` | 预览请求 |

*使用 `--body-json` / `--body-file` 时不需要这些 flag。

**返回值**包含 `iid`（MR 编号，用于后续 `repo mr comment`）和 `web_url`（控制台链接）。

### repo mr merge

合入合并请求。

```bash
# 普通合入
codearts-cli repo mr merge <repo_id> <mr_iid>

# 在仓库工作目录中可省略 repo_id
codearts-cli repo mr merge <mr_iid>

# Squash 合入
codearts-cli repo mr merge <repo_id> <mr_iid> \
  --squash --squash-message "feat: combined changes"
```

**API 参考**: [MergeMergeRequest](https://support.huaweicloud.com/api-codeartsrepo/MergeMergeRequest.html)

| Flag | 说明 |
| --- | --- |
| `--squash` | 压缩合并 |
| `--squash-message` | 压缩合并提交信息（需配合 `--squash`） |
| `--force-merge` | 强制合入（需具备相应权限，默认关闭） |
| `--dry-run` | 预览请求，不实际合入 |

### repo mr update / close / reopen

修改 MR 标题、描述和设置，或关闭 / 重开 MR。

```bash
# 修改标题、描述（描述传 "" 可清空）
codearts-cli repo mr update <repo_id> <mr_iid> \
  --title "feat: revised" --description "New description"

# 合并后删除源分支、Squash、仅合并人可合并
codearts-cli repo mr update <repo_id> <mr_iid> \
  --force-remove-source=true --squash=false --only-assignee-merge=false

# 关闭 / 重开
codearts-cli repo mr close <repo_id> <mr_iid>
codearts-cli repo mr reopen <repo_id> <mr_iid>
```

**API 参考**: [UpdateMergeRequest](https://support.huaweicloud.com/api-codeartsrepo/UpdateMergeRequest.html)

布尔设置必须显式传 `true` 或 `false`；未传的字段保持不变。所有命令支持 `--dry-run`。

### repo mr comment list

查询合并请求的检视意见（评论）列表。

```bash
codearts-cli repo mr comment list <repo_id> <mr_iid>

# 过滤 + 分页
codearts-cli repo mr comment list <repo_id> <mr_iid> --unresolved true --sort desc --limit 50
```

**API 参考**: [ListMergeRequestDiscussions](https://support.huaweicloud.com/api-codeartsrepo/ListMergeRequestDiscussions.html)

| Flag | 说明 |
| --- | --- |
| `--unresolved` | `true`（仅未解决）/ `false`（仅已解决），省略为全部 |
| `--author-id` | 按作者 user_id 过滤 |
| `--sort` | 按创建时间排序：`asc` / `desc` |
| `--offset` / `--limit` | 分页（limit 1-100，默认 20） |
| `--dry-run` | 预览请求 |

**返回值**：discussion 数组，每条含 `notes`（评论内容数组，`body` 即正文）、`severity`、`resolved`、`author` 等。

### repo mr comment add

给合并请求发检视意见。

```bash
# 简单评论
codearts-cli repo mr comment add <repo_id> <mr_iid> --body "LGTM"

# 带严重级别
codearts-cli repo mr comment add <repo_id> <mr_iid> \
  --body "参数未校验" --severity major

# 行级评论（需要 position 结构，用文件）
codearts-cli repo mr comment add <repo_id> <mr_iid> --body-file review.json
```

**API 参考**: [CreateMergeRequestDiscussion](https://support.huaweicloud.com/api-codeartsrepo/CreateMergeRequestDiscussion.html)

| Flag | 说明 |
| --- | --- |
| `--body`（必填*） | 评论内容 |
| `--severity` | `suggestion` / `minor` / `major` / `fatal` |
| `--assignee-id` | 指派人 |
| `--review-categories` | 评审分类 |
| `--review-modules` | 评审模块 |
| `--proposer-id` | 评审发起人 |
| `--line-types` | 行类型（行级评论场景） |
| `--body-json` / `--body-file` | 完整 JSON body（行级评论需要 position） |
| `--dry-run` | 预览请求 |

*使用 `--body-json` / `--body-file` 时不需要此 flag。

### repo member list

查询仓库成员列表。`<repository_id>` 必须是**正整数**（不是 UUID）。

```bash
# 所有成员
codearts-cli repo member list <repo_id>

# 按用户名 / 昵称 / 租户名模糊搜索
codearts-cli repo member list <repo_id> --search "zhang"

# 分页（offset 从 0 开始，limit 1-100，默认 20）
codearts-cli repo member list <repo_id> --offset 20 --limit 50

# 按权限点 + 动作过滤（如：有 code push 权限的成员）
codearts-cli repo member list <repo_id> --permission code --action push
```

**API 参考**: [ListMembers](https://support.huaweicloud.com/api-codeartsrepo/ListMembers.html)

| Flag | 说明 |
| --- | --- |
| `--search` | 在 user_name / user_nick_name / tenant_name 上模糊匹配 |
| `--offset` | 分页偏移（0-based，默认 0） |
| `--limit` | 每页条数（1-100，默认 20） |
| `--permission` | 权限点：`repository` / `code` / `member` / `branch` / `tag` / `mr` / `label` |
| `--action` | 动作（需配合 `--permission`，取值随权限点不同） |
| `--dry-run` | 预览请求 |

**`--action` 取值**（按 `--permission` 分）：

| permission | action |
| --- | --- |
| `repository` | `create` / `fork` / `delete` / `setting` |
| `code` | `push` / `download` |
| `member` | `create` / `update` / `delete` |
| `branch` | `create` / `delete` |
| `tag` | `create` / `delete` |
| `mr` | `create` / `update` / `comment` / `review` / `approve` / `merge` / `close` / `reopen` |
| `label` | `create` / `update` / `delete` |

**返回值**：成员 DTO 数组，字段包括 `user_id`、`user_name`、`user_nick_name`、`tenant_name`、`repository_role_name`、`service_license_status`（0=停用 / 1=正常）等。

## 典型工作流

```bash
# 1. 查询仓库列表，获取 repository_id
codearts-cli repo list --project-id <proj>
#  → repository_id: 8147520, repository_name: "nest-app-agent"

# 2. 创建 MR
MR_IID=$(codearts-cli repo mr create 8147520 \
  --title "feat: x" --source feat/x --target main 2>/dev/null \
  | jq -r '.iid')

# 3. 发检视意见
codearts-cli repo mr comment add 8147520 $MR_IID --body "请补单测" --severity minor

# 4. 查 MR 列表 / 读检视意见
codearts-cli repo mr list 8147520 --state opened
codearts-cli repo mr comment list 8147520 $MR_IID

# 5. 合入 MR（请先确认评审、流水线和合入条件均满足）
codearts-cli repo mr merge 8147520 $MR_IID
```
