package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	workdeck "workdeck.local/workdeck"
	"workdeck.local/workdeck/internal/mcp"
	"workdeck.local/workdeck/internal/server"
	"workdeck.local/workdeck/internal/workspace"
)

const usage = `WorkDeck · 人与 Agent 的共享工作区

[查看]
  workdeck status                                                (工作区精简总览：计数、活跃焦点与 Git 同步摘要)
  workdeck brief [--compact] | catalog | show ID | search 词 | version
  workdeck task list [--state ready] [--tag TAG] [--suggested-harness H] [--suggested-model M] [--suggested-bot B] [--compact] (兼容: list)
  workdeck idea list [--kind idea|suggestion] [--suggestion-state pending|adopted|declined] [--tag TAG] [--pending] [--compact] (兼容: inbox list)
  workdeck suggestion list [--suggestion-state pending|adopted|declined] [--pending] [--product 产品] [--compact]
  workdeck todo list [--state todo|completed|canceled] [--priority P1] [--product 产品] [--tag TAG] [--include-archived] [--compact]
  workdeck ready [--state ready|todo] [--product 产品] [--priority P1] [--actor NAME] [--compact] (无 ID 时返回未阻塞的活跃待办与任务队列)
  workdeck resource|activity|doc.pr.comments --path 文档或仓库路径  (activity 为单仓 GitHub 活动；看账本统计用 stats)
  workdeck stats [--days 7|30] [--product 产品]                    (只读统计：吞吐、周期、积压年龄、按 Agent 与元数据卫生)
  workdeck logs [--source all|tick|workers] [--tail N]             (只读查看守护进程日志，自动兼容旧临时路径)

[记录与编辑]
  workdeck idea add --body 原话 [--title 标题] [--priority P2] [--product 产品] [--kind suggestion] [--source-url 链接] [--reporter 提出人] [--actor 来源] (兼容: inbox add)
  workdeck idea show IDEA | idea list [--product 产品] [--priority P2] [--reporter 提出人] [--compact]
  workdeck suggestion add --body 建议 [--title 标题] [--priority P2] [--product 产品] [--reporter 提出人] [--source-url 链接] [--actor 来源]
  workdeck suggestion adopt IDEA [--target todo|task] | suggestion decline IDEA --note 原因
  workdeck idea update IDEA [--body 正文] [--title 标题] [--priority P1] [--product 产品] [--category 分类] [--score 1-5] [--tags a,b | --add-tag x | --remove-tag y] [--actor 来源]
  workdeck idea archive [--older-than 30d] [--state organized|inbox|all] [--quarter YYYY-QN] [--dry-run]
  workdeck comment ID --body 评论内容 [--kind note|review|decision] [--actor 来源] (跨状态评论)
  workdeck idea append IDEA --body 追加内容 [--note 说明] [--actor 来源] (往已有灵感正文末尾追加)
  workdeck idea todo IDEA | idea prompt IDEA | idea preview|apply IDEA --file pack.json
  workdeck todo add --body 待办 [--title 标题] [--priority P2] [--product 产品] [--depends-on ID] [--doc 文档路径] [--actor 来源]
  workdeck todo update TODO [--title 标题] [--body 正文] [--priority P1] [--product 产品] [--tags a,b | --add-tag x | --remove-tag y] [--note 说明] [--actor 来源]
  workdeck todo append TODO --body 追加内容 [--note 说明] [--actor 来源]
  workdeck todo set TODO --state completed|todo|canceled [--note 说明] [--actor 来源] | todo move TODO [--before TODO]
  workdeck todo archive [--older-than 30d] [--quarter YYYY-QN] [--dry-run]
  workdeck todo claim TODO --actor NAME [--host TAG] [--request-id ID] [--note 说明] | todo release TODO [--actor NAME]
  workdeck task add --title 标题 --body 要求 --criterion 验收项 [--ready] [--review] [--verify|--no-verify] [--suggested-harness H] [--suggested-model M] [--suggested-bot B] [--suggest-reason 理由]
  workdeck task update TASK [--priority P1] [--assignee NAME] [--tags a,b | --add-tag x | --remove-tag y] [--verify|--no-verify] [--suggested-harness H] --actor human

[任务流转]
  workdeck claim TASK --actor NAME [--host TAG] [--request-id ID] [--revision N] [--worktree [--repo 路径] [--branch 分支]] [--force-early --note 原因]
  workdeck ready|claim|progress|release|block|plan|approve|accept|reopen TASK --actor NAME [--note 内容] [--after 5h|--at 03:00] [--assignee NAME] [--session-ref 会话引用]
  workdeck cancel TASK --actor NAME --note 原因                  (取消未完结任务并转入 canceled；兼容 task cancel)
  workdeck reclaim TASK --revision N --actor NAME --note 原因     (执行者中断后收回 doing 为 ready)
  workdeck task supersede OLD --by NEW --actor NAME [--note 原因] (由新任务替代旧任务并关闭旧卡)
  workdeck next --actor NAME [--idle]                             (只查看可领队列，不领取)
  workdeck assigned --actor NAME [--notify] [--host-offline] [--include-unassigned] [--dry-run] (「分给我」增量到达提醒与去重)
  workdeck poll --actor NAME [--idle]                             (空闲时直接领取下一条任务)
  workdeck check TASK --index 1 --actor NAME
  workdeck report TASK --actor NAME --note 结果 --evidence 证据 --steps 体验步骤 [--issues 遗留问题] [--request-verify] [--session-ref 会话引用]
  workdeck verify TASK --actor human [--assignee NAME]            (发起独立验收任务，兼容旧命令: delegate)

[周期性任务]
  workdeck schedule list [--state active|paused|archived] [--mode fixed|after_completion|flexible] [--due]
  workdeck schedule add --title 标题 --body 说明 --mode fixed|after_completion|flexible --spec 规则 [--target todo|task] [--tz Asia/Shanghai] [--host any] [--auto-ready]
  workdeck schedule update|run|pause|resume|archive SCHED [--actor NAME]
  workdeck schedule tick [--now RFC3339] [--host TAG] [--with-sync] [--dry-run] [--actor NAME]
  workdeck schedule install-daemon [--interval 900] [--host TAG] [--with-sync] [--dry-run] | uninstall-daemon | daemon-status

[执行者名册与智能派工]
  workdeck roster list [--state active|paused] [--harness NAME]
  workdeck roster set NAME [--harness agy|codex|claude|opencode|gemini|cursor|grok-build|custom] [--mode interactive|headless|acp] [--model SLUG] [--effort low|medium|high] [--roles a,b] [--products p1,p2] [--priorities P2,P3] [--read-only|--read-write] [--status active|paused] [--max-daily N] [--timeout N] [--command "cmd {prompt}"] [--body 说明]
  workdeck roster pause NAME [--for 5h|--until 03:00] | resume|remove NAME
  workdeck roster plan [--agents a,b,c] [--state backlog|ready|all] [--product 产品] [--reassign] [--apply] [--open-ready]
  workdeck worker status [NAME] | run NAME [--interactive] [--dry-run] [--idle] | sweep [--dry-run] [--idle]
  workdeck worker pause-all | resume-all | install-daemon [--interval 1800] [--dry-run] | uninstall-daemon | daemon-status
  workdeck worktree status [--product 产品] [--repo 路径] | prune [--dry-run] [--force] [--product 产品] [--repo 路径]
  workdeck doctor [--repos] | setup [--apply] [--with-daemons]
  workdeck docs [list|search] [--product 产品] [--tier active|snapshot|archive|all] [--q 词] [--limit N]

[信号与通知]
  workdeck notice report --key KEY [--status ok|fail] [--severity info|warn|critical] [--title 标题] [--body 详情] [--threshold N] [--source-kind probe] [--product 产品]
  workdeck notice list [--state open|snoozed|resolved|promoted] [--severity info|warn|critical] [--key KEY] [--product 产品]
  workdeck notice show|snooze|resolve|dismiss|promote NOTICE [--for 24h] [--target todo|task] [--priority P1] [--note 说明]
  workdeck notifier status | notifier test [--channel NAME] [--severity info|warn|critical]

[扩展与视图]
  workdeck extensions list | extensions init [--title annual-review]
  workdeck views list | views show VIEW_ID | taxonomy

[工作区与服务]
  workdeck init [--plan] | catalog.scan | export|import --path workspace.zip | sync [init|info|preview|status|commit|pull|push|auto|auto-pull|history|hooks-status|hooks-install|hooks-remove]
  workdeck examples.seed | examples.clear                        (载入或一键清空演示示例数据)
  workdeck workspace.paths | workspace.use --path 工作区根目录
  workdeck workflow | skills.status | skills.show|skills.install|skills.uninstall --title workspace-coordinator [--state root|data|update]
  workdeck memory list [--target DOMAIN] [--tag TAG] [--q QUERY] [--broken] | show ID | doctor
  workdeck memory add --title 标题 [--id ID] [--path 路径|--source-url 链接|--body 摘要] [--target DOMAIN] [--mode always|on_demand|manual|off] [--tags a,b]
  workdeck memory set ID --mode always|on_demand|manual|off | remove ID | propose --title 标题 --note 候选记忆 [--target DOMAIN] [--actor NAME] | assemble [--target DOMAIN] [ID...]
  workdeck memory inbox | promote INBOX_ID [--id CUSTOM_ID] [--mode on_demand|always|manual|off] [--domain D] [--path P|--source-url U] [--tags a,b] | inbox.drop INBOX_ID | inbox.clear
  workdeck agent.draft|agent.open --actor NAME [--state cursor|codex|claude|chatgpt|gemini|orca|t3code|linked] [--note 消息]
  workdeck agent.bind --actor NAME --path 对话链接 [--revision 修订]
  workdeck serve [--open]                        启动本机 Web 控制台（随机端口，输出带 #token 的访问链接）
  workdeck open | mcp [--profile core|admin|full] [--http 127.0.0.1:8787] [--token SECRET]  启动桌面端或 MCP 服务（默认 core 精简工具集）

通用参数  --dir 数据目录  --catalog-root 多仓容器  --format auto|table|md|json  --json  --compact  --limit N  --id-only
环境变量  WORKDECK_HOME  WORKDECK_CATALOG  WORKDECK_FORMAT  WORKDECK_MCP_TOKEN  WORKDECK_MCP_PROFILE
说明：兼容 todo.add / todo.list / todo.update / todo.set / todo.move / inbox.* / add / list / delegate 等旧写法。
输出格式：交互终端（TTY）默认 table（可读表格/详情卡片），管道与脚本默认 json；AI/Agent 推荐 --format md（紧凑 Markdown）或 --json --compact。idea prompt 默认输出纯文本。`

// Run parses CLI arguments and executes the requested WorkDeck command.
func Run(args []string) error {
	if len(args) == 0 {
		fmt.Println(usage)
		return nil
	}
	if hasHelpFlag(args) {
		fmt.Println(helpTextForArgs(args))
		return nil
	}
	in := workspace.Input{}
	dir := os.Getenv("WORKDECK_HOME")
	root := os.Getenv("WORKDECK_CATALOG")
	var pos []string
	var file, mcpHTTP, formatFlag string
	mcpToken := os.Getenv("WORKDECK_MCP_TOKEN")
	mcpProfile := os.Getenv("WORKDECK_MCP_PROFILE")
	var parent, openBrowser, explicitJSON, idOnly, showVersion bool
	limit := -1
	for i := 0; i < len(args); i++ {
		k := args[i]
		if !strings.HasPrefix(k, "--") {
			pos = append(pos, k)
			continue
		}
		switch k {
		case "--version":
			showVersion = true
			continue
		case "--review", "--no-review":
			in.ReviewSet = true
			in.Review = k == "--review"
			continue
		case "--verify", "--no-verify":
			in.VerifySet = true
			in.Verify = k == "--verify"
			continue
		case "--request-verify":
			in.RequestVerify = true
			continue
		case "--need-decision", "--no-need-decision":
			in.NeedDecisionSet = true
			in.NeedDecision = k == "--need-decision"
			continue
		case "--force-early":
			in.ForceEarly = true
			continue
		case "--idle":
			in.Idle = true
			continue
		case "--due":
			in.DueOnly = true
			continue
		case "--dry-run":
			in.DryRun = true
			continue
		case "--worktree":
			in.WithWorktree = true
			continue
		case "--force":
			in.Force = true
			continue
		case "--with-sync", "--with-daemons":
			in.WithSync = true
			continue
		case "--read-only":
			in.AgentReadOnlySet = true
			in.AgentReadOnly = true
			continue
		case "--read-write":
			in.AgentReadOnlySet = true
			in.AgentReadOnly = false
			continue
		case "--apply":
			in.Apply = true
			continue
		case "--reassign":
			in.Reassign = true
			continue
		case "--open-ready":
			in.AutoReadySet = true
			in.AutoReady = true
			continue
		case "--interactive":
			in.Interactive = true
			continue
		case "--include-archived":
			in.IncludeArchived = true
			continue
		case "--compact":
			in.Compact = true
			continue
		case "--pending":
			in.Pending = true
			continue
		case "--proactive":
			in.ProactiveOnly = true
			continue
		case "--broken":
			in.BrokenOnly = true
			continue
		case "--plan":
			in.Plan = true
			continue
		case "--repos":
			in.ReposAudit = true
			continue
		case "--notify":
			in.Notify = true
			continue
		case "--host-offline":
			in.HostOffline = true
			continue
		case "--include-unassigned":
			in.IncludeUnassigned = true
			continue
		case "--ready", "--auto-ready", "--no-auto-ready":
			in.AutoReadySet = true
			in.AutoReady = k != "--no-auto-ready"
			continue
		case "--parent":
			parent = true
			continue
		case "--open":
			openBrowser = true
			continue
		case "--json":
			explicitJSON = true
			continue
		case "--id-only":
			idOnly = true
			continue
		}
		if i+1 >= len(args) {
			return fmt.Errorf("%s 缺少值", k)
		}
		i++
		v := args[i]
		switch k {
		case "--dir":
			dir = v
		case "--catalog-root":
			root = v
		case "--file":
			file = v
		case "--format":
			formatFlag = v
		case "--limit":
			x, e := strconv.Atoi(v)
			if e != nil || x < 0 {
				return fmt.Errorf("%s 需要非负整数", k)
			}
			limit = x
			in.Limit = x
		case "--title":
			in.Title = v
		case "--body":
			in.Body = v
		case "--product":
			in.Product = v
		case "--priority":
			in.Priority = v
		case "--kind":
			in.Kind = v
		case "--doc":
			in.Doc = v
		case "--reporter":
			in.Reporter = v
		case "--source-channel":
			in.SourceChannel = v
		case "--reviewer":
			in.Reviewer = v
		case "--verifier":
			in.Verifier = v
		case "--issue-url":
			in.IssueURL = v
		case "--source-url":
			in.SourceURL = v
			in.SourceURLSet = true
		case "--suggestion-state":
			in.SuggestionState = v
		case "--target", "--domain":
			in.Target = v
		case "--id":
			in.LinkID = v
		case "--tag":
			in.Tag = v
		case "--tags":
			in.TagsSet = true
			in.Tags = append(in.Tags, v)
		case "--add-tag":
			in.AddTags = append(in.AddTags, v)
		case "--remove-tag":
			in.RemoveTags = append(in.RemoveTags, v)
		case "--category":
			in.Category = v
			in.CategorySet = true
		case "--score":
			x, e := strconv.Atoi(v)
			if e != nil || x < 0 || x > 5 {
				return fmt.Errorf("%s 需要 0–5 整数", k)
			}
			in.Score = x
			in.ScoreSet = true
		case "--min-score":
			x, e := strconv.Atoi(v)
			if e != nil || x < 1 || x > 5 {
				return fmt.Errorf("%s 需要 1–5 整数", k)
			}
			in.MinScore = x
		case "--comment-kind":
			in.CommentKind = v
		case "--q", "--query":
			in.Query = v
		case "--tier":
			in.Tier = v
		case "--by":
			in.SupersededBy = v
		case "--suggested-harness":
			in.SuggestedHarness = v
			in.SuggestedHarnessSet = true
		case "--suggested-model":
			in.SuggestedModel = v
			in.SuggestedModelSet = true
		case "--suggested-bot", "--suggested-agent":
			in.SuggestedBot = v
			in.SuggestedBotSet = true
		case "--suggest-reason":
			in.SuggestReason = v
			in.SuggestReasonSet = true
		case "--discovery-mode":
			in.DiscoveryMode = v
			in.DiscoveryModeSet = true
		case "--criterion":
			in.Criteria = append(in.Criteria, v)
		case "--depends-on":
			in.DependsOnSet = true
			if strings.TrimSpace(v) != "" {
				in.DependsOn = append(in.DependsOn, v)
			}
		case "--assignee":
			in.Assignee = v
			in.AssignSet = true
		case "--actor", "--agent":
			in.Actor = v
		case "--request-id":
			in.RequestID = v
		case "--commit":
			in.Commit = v
		case "--ticket":
			in.Ticket = v
		case "--note":
			in.Note = v
		case "--steps":
			in.Steps = v
		case "--evidence":
			in.Evidence = v
		case "--issues":
			in.Issues = v
		case "--state":
			in.State = v
		case "--path", "--output":
			in.Path = v
		case "--repo":
			in.Repo = v
		case "--branch":
			in.Branch = v
		case "--session-ref":
			in.SessionRef = v
		case "--before":
			in.Before = v
		case "--mode":
			in.ScheduleMode = v
		case "--spec":
			in.ScheduleSpec = v
		case "--tz", "--timezone":
			in.Timezone = v
		case "--miss-policy":
			in.MissPolicy = v
		case "--dispatch":
			in.DispatchMode = v
		case "--host":
			in.HostTag = v
		case "--now":
			in.Now = v
		case "--older-than":
			in.OlderThan = v
		case "--quarter":
			in.Quarter = v
		case "--key":
			in.NoticeKey = v
		case "--status":
			in.Status = v
		case "--severity":
			in.Severity = v
		case "--source-kind":
			in.SourceKind = v
		case "--for":
			in.SnoozeFor = v
		case "--after":
			in.After = v
		case "--at", "--until", "--start-after":
			in.StartAfter = v
		case "--channel":
			in.Channel = v
		case "--threshold":
			x, e := strconv.Atoi(v)
			if e != nil || x < 1 {
				return fmt.Errorf("%s 需要正整数", k)
			}
			in.FailureThreshold = x
		case "--source":
			in.LogSource = v
		case "--tail":
			x, e := strconv.Atoi(v)
			if e != nil || x < 1 {
				return fmt.Errorf("%s 需要正整数", k)
			}
			in.Tail = x
		case "--days":
			x, e := strconv.Atoi(v)
			if e != nil || x < 1 {
				return fmt.Errorf("%s 需要正整数", k)
			}
			in.Days = x
		case "--interval":
			x, e := strconv.Atoi(v)
			if e != nil || x < 1 {
				return fmt.Errorf("%s 需要正整数", k)
			}
			in.Interval = x
		case "--harness":
			in.AgentHarness = v
		case "--session-mode":
			in.AgentSessionMode = v
		case "--model":
			in.AgentModel = v
			in.AgentModelSet = true
		case "--effort":
			in.AgentEffort = v
		case "--roles":
			in.AgentRoles = append(in.AgentRoles, v)
			in.AgentRolesSet = true
		case "--products":
			in.AgentProducts = append(in.AgentProducts, v)
			in.AgentProductsSet = true
		case "--priorities":
			in.AgentPriorities = append(in.AgentPriorities, v)
			in.AgentPrioritiesSet = true
		case "--agents":
			in.Agents = append(in.Agents, v)
		case "--command":
			in.AgentCommandRaw = v
			in.AgentCommandSet = true
		case "--max-daily":
			x, e := strconv.Atoi(v)
			if e != nil || x < 0 {
				return fmt.Errorf("%s 需要非负整数", k)
			}
			in.AgentMaxDaily = x
			in.AgentMaxDailySet = true
		case "--timeout":
			x, e := strconv.Atoi(v)
			if e != nil || x < 1 {
				return fmt.Errorf("%s 需要正整数", k)
			}
			in.AgentTimeoutSec = x
			in.AgentTimeoutSet = true
		case "--http":
			mcpHTTP = v
		case "--token":
			mcpToken = v
		case "--profile":
			mcpProfile = v
		case "--index", "--revision":
			x, e := strconv.Atoi(v)
			if e != nil || x < 1 {
				return fmt.Errorf("%s 需要正整数", k)
			}
			if k == "--index" {
				in.Index = x
			} else {
				in.Revision = x
			}
		default:
			return fmt.Errorf("未知参数 %s", k)
		}
	}
	if showVersion || (len(pos) > 0 && pos[0] == "version") {
		extra := pos
		if len(extra) > 0 && extra[0] == "version" {
			extra = extra[1:]
		}
		if len(extra) > 0 {
			return fmt.Errorf("version 命令不支持参数 %s", strings.Join(extra, " "))
		}
		if explicitJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]string{"version": strings.TrimSpace(workdeck.Version)})
		}
		fmt.Print(workdeck.Version)
		return nil
	}
	if len(pos) > 0 && pos[0] == "help" {
		fmt.Println(helpTextForArgs(args))
		return nil
	}
	if len(pos) == 0 {
		return errors.New(usage)
	}
	in.Action = pos[0]
	pos = pos[1:]
	switch in.Action {
	case "comment":
		if in.CommentKind == "" && in.Kind != "" {
			in.CommentKind = in.Kind
			in.Kind = ""
		}
	case "inbox", "idea":
		if len(pos) > 0 {
			sub := pos[0]
			pos = pos[1:]
			if sub == "show" {
				in.Action = "show"
			} else {
				in.Action = "inbox." + sub
			}
		}
	case "suggestion":
		if len(pos) > 0 {
			sub := pos[0]
			pos = pos[1:]
			if sub == "show" {
				in.Action = "show"
			} else {
				in.Action = "inbox." + sub
			}
			if (sub == "list" || sub == "add") && in.Kind == "" {
				in.Kind = "suggestion"
			}
		}
	case "todo":
		if len(pos) > 0 {
			in.Action = "todo." + pos[0]
			pos = pos[1:]
		}
	case "schedule", "schedules":
		if len(pos) > 0 {
			in.Action = "schedule." + pos[0]
			pos = pos[1:]
		} else {
			in.Action = "schedule.list"
		}
	case "roster", "rosters":
		if len(pos) > 0 {
			in.Action = "roster." + pos[0]
			pos = pos[1:]
		} else {
			in.Action = "roster.list"
		}
		if in.Action == "roster.set" && in.AgentSessionMode == "" && in.ScheduleMode != "" {
			in.AgentSessionMode = in.ScheduleMode
		}
	case "worker", "workers":
		if len(pos) > 0 {
			in.Action = "worker." + pos[0]
			pos = pos[1:]
		} else {
			in.Action = "worker.status"
		}
	case "worktree", "worktrees":
		if len(pos) == 0 {
			in.Action = "worktree.status"
		} else {
			sub := strings.ToLower(strings.TrimSpace(pos[0]))
			pos = pos[1:]
			switch sub {
			case "status", "prune":
				in.Action = "worktree." + sub
			default:
				return fmt.Errorf("worktree 仅支持 status 与 prune 子命令，不支持 %q（创建与上下文感知请使用 claim --worktree / progress / report）", sub)
			}
		}
	case "notice", "notices":
		if len(pos) > 0 {
			sub := pos[0]
			pos = pos[1:]
			if sub == "show" {
				in.Action = "show"
			} else {
				in.Action = "notice." + sub
			}
		} else {
			in.Action = "notice.list"
		}
	case "notifier", "notifiers":
		if len(pos) > 0 {
			in.Action = "notifier." + pos[0]
			pos = pos[1:]
		} else {
			in.Action = "notifier.status"
		}
	case "extensions":
		if len(pos) > 0 {
			in.Action = "extensions." + pos[0]
			pos = pos[1:]
		} else {
			in.Action = "extensions.list"
		}
	case "views":
		if len(pos) > 0 {
			in.Action = "views." + pos[0]
			pos = pos[1:]
		} else {
			in.Action = "views.list"
		}
	case "memory", "memories":
		if len(pos) > 0 {
			if pos[0] == "inbox" && len(pos) > 1 && (pos[1] == "drop" || pos[1] == "clear") {
				in.Action = "memory.inbox." + pos[1]
				pos = pos[2:]
			} else {
				in.Action = "memory." + pos[0]
				pos = pos[1:]
			}
		} else {
			in.Action = "memory.list"
		}
	case "task":
		if len(pos) > 0 {
			sub := pos[0]
			pos = pos[1:]
			if sub == "verify" {
				in.Action = "delegate"
			} else {
				in.Action = sub
			}
		}
	case "verify":
		in.Action = "delegate"
	case "docs":
		if len(pos) > 0 && (pos[0] == "list" || pos[0] == "search") {
			in.Action = "docs." + pos[0]
			pos = pos[1:]
		} else {
			in.Action = "docs.list"
		}
	case "init":
		if in.Plan {
			in.Action = "init.plan"
		}
	case "doctor":
		if in.ReposAudit {
			in.Action = "doctor.repos"
		}
	}
	if len(pos) > 0 {
		switch in.Action {
		case "search", "docs.search":
			in.Query = strings.Join(pos, " ")
		case "memory.assemble":
			in.Query = strings.Join(pos, ",")
		case "sync":
			in.State = pos[0]
		default:
			in.ID = pos[0]
		}
	}
	if file != "" {
		if e := workspace.ValidateLocation(file); e != nil {
			return e
		}
		b, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		switch in.Action {
		case "inbox.apply", "inbox.preview":
			if e = json.Unmarshal(b, &in.Pack); e != nil {
				return e
			}
		case "inbox.add", "inbox.update", "inbox.append", "todo.add", "todo.update", "todo.append", "add", "update":
			in.Body = string(b)
		case "plan":
			in.Note = string(b)
		default:
			return errors.New("该命令不支持 --file")
		}
	}
	if in.Action == "workspace.use" {
		if in.Path == "" {
			return errors.New("请选择工作区根目录")
		}
		root, dir = in.Path, ""
	}
	explicitCatalog := root != ""
	location, e := workspace.ResolveLocation(root, dir)
	if e != nil {
		return e
	}
	dir, root = location.Data, location.Root
	if in.Doc != "" {
		in.Doc = normalizeDocArg(in.Doc, dir, root)
	}
	if in.Action == "workspace.paths" {
		return json.NewEncoder(os.Stdout).Encode(location)
	}
	scanOnInit := root == dir || dir == filepath.Join(root, ".workdeck") || explicitCatalog
	if in.Action == "catalog.scan" && !scanOnInit {
		return errors.New("扫描独立数据目录时请用 --catalog-root 指定要扫描的工作区")
	}
	prepare := func() error {
		if err := location.Prepare(); err != nil {
			return err
		}
		if scanOnInit {
			return location.InitializeCatalog()
		}
		return nil
	}
	if in.Action == "workspace.use" {
		if e := prepare(); e != nil {
			return e
		}
		if e := os.MkdirAll(workspace.PreferencesDir(), 0700); e != nil {
			return e
		}
		b, e := json.Marshal(location.Root)
		if e != nil {
			return e
		}
		if e := workspace.AtomicWrite(workspace.PreferencesDir(), "root.json", b); e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(location)
	}
	if in.Action == "init" || in.Action == "serve" || in.Action == "open" {
		if e := prepare(); e != nil {
			return e
		}
		if in.Action == "serve" || in.Action == "open" {
			return server.Serve(dir, root, parent, openBrowser || in.Action == "open")
		}
		fmt.Printf("WorkDeck · %s\n", dir)
		return nil
	}
	if in.Action == "mcp" {
		return mcp.ServeWithProfile(dir, root, mcpHTTP, mcpToken, mcpProfile)
	}
	var out any
	switch in.Action {
	case "export", "import":
		out, e = workspace.WithStore(dir, func(s *workspace.Store) (any, error) {
			if in.Action == "export" {
				return s.Export(in.Path)
			}
			return s.Restore(in.Path)
		})
	default:
		out, e = workspace.Dispatch(dir, root, in)
	}
	if e != nil {
		return e
	}
	emitMetadataWarnings(os.Stderr, dir, in, out)
	if idOnly {
		if id, ok := extractRecordID(out); ok {
			fmt.Println(id)
			return nil
		}
		return errors.New("当前命令返回结果不包含单一记录编号，无法使用 --id-only")
	}
	isTTY := isStdoutTTY()
	outFormat, err := resolveOutputFormat(formatFlag, explicitJSON, isTTY)
	if err != nil {
		return err
	}
	if s, ok := out.(string); ok && !explicitJSON && formatFlag != "json" {
		fmt.Println(s)
		return nil
	}
	err = renderOutput(os.Stdout, out, formatOptions{
		Format:   outFormat,
		Compact:  in.Compact,
		Limit:    limit,
		UseColor: colorEnabled(isTTY && outFormat == formatTable),
		Action:   in.Action,
	})
	if p, ok := out.(workspace.PendingClaim); ok && err == nil {
		return errors.New("pending_claim: " + p.Message)
	}
	if report, ok := out.(workspace.TickReport); ok && report.SyncError != "" && err == nil {
		return errors.New(report.SyncError)
	}
	return err
}

func emitMetadataWarnings(w io.Writer, dir string, in workspace.Input, out any) {
	switch in.Action {
	case "inbox.add", "todo.add", "add", "inbox.update", "todo.update", "update":
	default:
		return
	}
	var effPrio, effProd string
	switch v := out.(type) {
	case workspace.Record:
		effPrio, effProd = v.Priority, v.Product
	case *workspace.Record:
		if v != nil {
			effPrio, effProd = v.Priority, v.Product
		}
	default:
		return
	}
	if in.Action == "inbox.add" || in.Action == "todo.add" || in.Action == "add" {
		for _, msg := range workspace.MetadataWarnings(in.Action, in.Title, in.Priority, effPrio, effProd) {
			fmt.Fprintln(w, msg)
		}
	}
	if in.Product != "" || in.Action == "inbox.add" || in.Action == "todo.add" || in.Action == "add" {
		recID, _ := extractRecordID(out)
		if msg := workspace.ProductCaseWarning(dir, effProd, recID); msg != "" {
			fmt.Fprintln(w, msg)
		}
	}
}

func extractRecordID(out any) (string, bool) {
	switch v := out.(type) {
	case workspace.Record:
		if v.ID != "" {
			return v.ID, true
		}
	case *workspace.Record:
		if v != nil && v.ID != "" {
			return v.ID, true
		}
	default:
		b, err := json.Marshal(out)
		if err != nil {
			return "", false
		}
		var probe struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(b, &probe); err == nil && probe.ID != "" {
			return probe.ID, true
		}
	}
	return "", false
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "--help" || a == "-h" {
			return true
		}
	}
	return false
}

func isBoolFlag(k string) bool {
	switch k {
	case "--review", "--no-review",
		"--need-decision", "--no-need-decision",
		"--idle", "--due", "--dry-run", "--worktree", "--force", "--with-sync", "--with-daemons", "--include-archived", "--broken",
		"--compact", "--pending",
		"--read-only", "--read-write", "--apply", "--reassign", "--open-ready", "--interactive",
		"--ready", "--auto-ready", "--no-auto-ready",
		"--parent", "--open", "--json", "--id-only",
		"--help", "-h", "--version":
		return true
	}
	return false
}

func helpTextForArgs(args []string) string {
	var topic string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "help" || a == "--help" || a == "-h" {
			continue
		}
		if strings.HasPrefix(a, "--") {
			if !isBoolFlag(a) && i+1 < len(args) {
				i++
			}
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		topic = strings.ToLower(strings.TrimSpace(a))
		break
	}
	if topic == "" {
		return usage
	}
	var matched []string
	for _, line := range strings.Split(usage, "\n") {
		if strings.Contains(strings.ToLower(line), "workdeck "+topic) || strings.Contains(strings.ToLower(line), "| "+topic) {
			matched = append(matched, line)
		}
	}
	if len(matched) == 0 {
		return usage
	}
	return fmt.Sprintf("WorkDeck · %s 用法\n%s\n\n通用参数  --dir 数据目录  --catalog-root 多仓容器  --format auto|table|md|json  --json  --compact  --limit N  --id-only", topic, strings.Join(matched, "\n"))
}

func normalizeDocArg(raw, dir, root string) string {
	doc := strings.TrimSpace(raw)
	if doc == "" || strings.ContainsAny(doc, "\r\n") || !filepath.IsAbs(doc) {
		return raw
	}
	cleanDoc := filepath.Clean(doc)
	for _, base := range []string{root, dir} {
		if base == "" {
			continue
		}
		if rel, ok := relLocalPath(base, cleanDoc); ok {
			return rel
		}
	}
	return raw
}

func relLocalPath(base, target string) (string, bool) {
	if rel, err := filepath.Rel(filepath.Clean(base), target); err == nil {
		slashed := filepath.ToSlash(rel)
		if filepath.IsLocal(slashed) && slashed != "." {
			return slashed, true
		}
	}
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", false
	}
	resolvedTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		parent, perr := filepath.EvalSymlinks(filepath.Dir(target))
		if perr != nil {
			return "", false
		}
		resolvedTarget = filepath.Join(parent, filepath.Base(target))
	}
	if rel, err := filepath.Rel(resolvedBase, resolvedTarget); err == nil {
		slashed := filepath.ToSlash(rel)
		if filepath.IsLocal(slashed) && slashed != "." {
			return slashed, true
		}
	}
	return "", false
}
