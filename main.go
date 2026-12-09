package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed VERSION
var releaseVersion string

const usage = `WorkDeck · 人与 Agent 的共享工作区
workdeck init | brief | catalog | catalog.scan | list [--state ready] | show ID | search 词
workdeck inbox add --body 原话 | inbox list | inbox prompt IDEA
workdeck inbox preview|apply IDEA --file pack.json
workdeck add --title 标题 --body 要求 --criterion 验收项 [--review] [--priority P1]
workdeck update TASK [--priority P1] [--assignee NAME] --actor human
workdeck ready|claim|progress|release|block|plan|approve|accept|reopen TASK --actor NAME [--note 内容]
workdeck next --actor NAME [--idle] | check TASK --index 1 --actor NAME
workdeck report TASK --actor NAME --note 结果 --evidence 证据 --steps 体验步骤 [--issues 遗留问题]
workdeck delegate TASK --actor human [--assignee NAME]
workdeck resource|activity|doc.pr.comments --path 文档或仓库路径
workdeck export|import --path workspace.zip | sync [status|pull|push|auto]
workdeck todo.add --body 待办 [--title 标题] [--priority P2] [--product 产品] [--doc 文档路径] [--actor 来源]
workdeck todo.list [--state todo|completed] [--priority P1] [--product 产品] | todo.set TODO编号 --state completed|todo
workdeck inbox todo IDEA编号 | todo.move TODO编号 [--before TODO编号]
workdeck workflow | skills.status | skills.show|skills.install --title workspace-coordinator
workdeck agent.draft|agent.open --actor NAME [--state codex|claude|chatgpt|gemini|linked] [--note 消息]
workdeck agent.bind --actor NAME --path 对话链接 [--revision 修订]
workdeck poll --actor NAME [--idle]
workdeck workspace.paths | workspace.use --path 工作区根目录
workdeck serve [--open] | open | mcp [--http 127.0.0.1:8787] [--token SECRET]
通用参数  --dir 数据目录  --catalog-root 多仓容器  --json
环境变量  WORKDECK_HOME  WORKDECK_CATALOG  WORKDECK_MCP_TOKEN
查询与写入默认输出 JSON。inbox prompt 默认输出可复制的纯文本。`

func main() {
	if e := entry(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func entry(args []string) error {
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		fmt.Print(releaseVersion)
		return nil
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	in := Input{}
	dir := os.Getenv("WORKDECK_HOME")
	root := os.Getenv("WORKDECK_CATALOG")
	var pos []string
	var file, mcpHTTP string
	mcpToken := os.Getenv("WORKDECK_MCP_TOKEN")
	var parent, openBrowser, explicitJSON bool
	for i := 0; i < len(args); i++ {
		k := args[i]
		if !strings.HasPrefix(k, "--") {
			pos = append(pos, k)
			continue
		}
		switch k {
		case "--review", "--no-review":
			in.reviewSet = true
			in.Review = k == "--review"
			continue
		case "--idle":
			in.Idle = true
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
		case "--title":
			in.Title = v
		case "--body":
			in.Body = v
		case "--product":
			in.Product = v
		case "--priority":
			in.Priority = v
		case "--doc":
			in.Doc = v
		case "--criterion":
			in.Criteria = append(in.Criteria, v)
		case "--assignee":
			in.Assignee = v
			in.assignSet = true
		case "--actor", "--agent":
			in.Actor = v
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
		case "--before":
			in.Before = v
		case "--http":
			mcpHTTP = v
		case "--token":
			mcpToken = v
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
	if len(pos) == 0 {
		return errors.New(usage)
	}
	in.Action = pos[0]
	pos = pos[1:]
	if in.Action == "inbox" && len(pos) > 0 {
		in.Action += "." + pos[0]
		pos = pos[1:]
	}
	if len(pos) > 0 {
		switch in.Action {
		case "search":
			in.Query = strings.Join(pos, " ")
		case "sync":
			in.State = pos[0]
		default:
			in.ID = pos[0]
		}
	}
	if file != "" {
		if e := validateLocation(file); e != nil {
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
		case "inbox.add", "todo.add", "add":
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
	location, e := resolveLocation(root, dir)
	if e != nil {
		return e
	}
	dir, root = location.Data, location.Root
	if in.Action == "workspace.paths" {
		return json.NewEncoder(os.Stdout).Encode(location)
	}
	scanOnInit := root == dir || dir == filepath.Join(root, ".workdeck") || explicitCatalog
	if in.Action == "catalog.scan" && !scanOnInit {
		return errors.New("扫描独立数据目录时请用 --catalog-root 指定要扫描的工作区")
	}
	prepare := func() error {
		if err := location.prepare(); err != nil {
			return err
		}
		if scanOnInit {
			return location.initializeCatalog()
		}
		return nil
	}
	if in.Action == "workspace.use" {
		if e := prepare(); e != nil {
			return e
		}
		if e := os.MkdirAll(preferencesDir(), 0700); e != nil {
			return e
		}
		b, e := json.Marshal(location.Root)
		if e != nil {
			return e
		}
		if e := atomicWrite(preferencesDir(), "root.json", b); e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(location)
	}
	if in.Action == "init" || in.Action == "serve" || in.Action == "open" {
		if e := prepare(); e != nil {
			return e
		}
		if in.Action == "serve" || in.Action == "open" {
			return serve(dir, root, parent, openBrowser || in.Action == "open")
		}
		fmt.Printf("WorkDeck · %s\n", dir)
		return nil
	}
	if in.Action == "mcp" {
		return serveMCP(dir, root, mcpHTTP, mcpToken)
	}
	var out any
	switch in.Action {
	case "export", "import":
		out, e = withStore(dir, func(s *Store) (any, error) {
			if in.Action == "export" {
				return s.export(in.Path)
			}
			return s.restore(in.Path)
		})
	default:
		out, e = dispatch(dir, root, in)
	}
	if e != nil {
		return e
	}
	if s, ok := out.(string); ok && !explicitJSON {
		fmt.Println(s)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
func dispatch(dir, root string, in Input) (any, error) {
	l := Location{root, dir}
	switch in.Action {
	case "sync":
		return withStore(dir, func(s *Store) (any, error) { return gitSync(s.Dir, in.State) })
	case "workflow":
		return agentWorkflow, nil
	case "skills.show":
		return skillText(in.Title)
	case "agent.pollPrompt":
		return pollPrompt(dir, root, in.Actor)
	case "skills.status":
		return skillStatus(dir), nil
	case "skills.install":
		return installSkill(dir, in.Title)
	case "agent.draft", "agent.open":
		return openHandoff(dir, root, in)
	case "models", "suggest":
		return localModel(dir, in, ollama)
	case "catalog":
		return l.catalog(), nil
	case "catalog.scan":
		return withStore(dir, func(_ *Store) (any, error) { return l.scanCatalog() })
	case "resource":
		return l.resource(in.Path)
	case "repo.status", "open.repo", "open.guide":
		return l.catalogAction(in.Path, in.Action)
	case "activity":
		return l.activity(in.Path)
	case "doc.pr.comments":
		return l.docPRComments(in.Path)
	case "doc.pr.comment":
		return l.docPRComment(in.Path, in.Note, in.ID)
	case "doc.pr.resolve":
		return l.docPRResolve(in.Path, in.ID, in.State)
	}
	return withStore(dir, func(s *Store) (any, error) { return s.run(in) })
}
