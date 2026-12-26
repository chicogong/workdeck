package workspace

import (
	"os"
	"path/filepath"
	"time"
)

var exampleRecordIDs = map[string]bool{
	"CARD-000000000000e001":  true,
	"TASK-000000000000e002":  true,
	"TASK-000000000000e003":  true,
	"TASK-000000000000e004":  true,
	"TODO-000000000000e005":  true,
	"TODO-000000000000e006":  true,
	"IDEA-000000000000e007":  true,
	"IDEA-000000000000e008":  true,
	"SCHED-000000000000e009": true,
	"SCHED-000000000000e010": true,
}

func buildExampleRecords() []Record {
	base := time.Now().UTC()
	ts := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339Nano) }
	return []Record{
		{
			ID:        "CARD-000000000000e001",
			Title:     "星云笔记",
			State:     "product",
			Shape:     "本地优先知识库 · Web + Mac",
			Blueprint: "用纯 Markdown 管理团队知识与灵感，支持离线秒开与多 AI 协作检索。",
			NextStep:  "验收首屏秒开优化并拍板附件导出策略",
			Created:   ts(-48 * time.Hour),
			Updated:   ts(-2 * time.Hour),
			Revision:  1,
			Reporter:  "workdeck-example",
			Body:      "用于展示 WorkDeck 协作大盘、待验收交付与 Agent 进度的虚构示例产品，可随时一键清空。",
			History:   []Event{{At: ts(-48 * time.Hour), Actor: "workdeck-example", Action: "create", Note: "演示示例产品"}},
		},
		{
			ID:       "TASK-000000000000e002",
			Title:    "首屏加载提速与离线缓存落地",
			State:    "verify",
			Priority: "P1",
			Kind:     "feature",
			Product:  "星云笔记",
			Reporter: "workdeck-example",
			ReportBy: "codex",
			Created:  ts(-5 * time.Hour),
			Updated:  ts(-18 * time.Minute),
			Revision: 3,
			Body:     "优化知识库首屏加载耗时，将 1000 篇文档冷启动时间压到 300ms 以内，并支持断网只读浏览。",
			Checks: []Check{
				{Text: "冷启动首屏渲染 < 300ms（1000 篇文档基准）", Done: true},
				{Text: "断网状态下可正常浏览最近打开的文档", Done: true},
				{Text: "补充基准测试并全部通过", Done: true},
			},
			Report:   "已改为增量索引 + IndexedDB 本地快照缓存，首屏冷启动从 1.4s 降至 190ms，断网可读。",
			Evidence: "npm test 全部 42/42 通过；1000 篇文档压测 P95 冷启动 190ms。",
			Steps:    "1. 打开星云笔记首页观察首屏秒开效果；\n2. 在浏览器开发者工具切到 Offline 模式刷新页面，确认文档仍可正常阅读。",
			History: []Event{
				{At: ts(-5 * time.Hour), Actor: "coordinator", Action: "create", Note: "拆解性能优化任务"},
				{At: ts(-3 * time.Hour), Actor: "codex", Action: "claim", Note: "领取任务"},
				{At: ts(-18 * time.Minute), Actor: "codex", Action: "report", Note: "提交交付，等待人工验收"},
			},
		},
		{
			ID:       "TASK-000000000000e003",
			Title:    "多端同步冲突提示条与自动回退",
			State:    "doing",
			Priority: "P1",
			Kind:     "feature",
			Product:  "星云笔记",
			Owner:    "claude-code",
			Reporter: "workdeck-example",
			Created:  ts(-3 * time.Hour),
			Updated:  ts(-12 * time.Minute),
			Revision: 2,
			Body:     "当两台设备同时改写同一篇笔记时，顶部展示清晰的冲突提示条，并提供保留本地/拉取远端一键选择。",
			Checks: []Check{
				{Text: "冲突检测不破坏本地未保存内容", Done: true},
				{Text: "补齐浅色/暗色主题提示条样式与单测", Done: false},
			},
			History: []Event{
				{At: ts(-3 * time.Hour), Actor: "coordinator", Action: "create", Note: "安排同步体验升级"},
				{At: ts(-12 * time.Minute), Actor: "claude-code", Action: "progress", Note: "已完成冲突检测逻辑，正在补 UI 单测"},
			},
		},
		{
			ID:           "TASK-000000000000e004",
			Title:        "确认导出压缩包是否默认包含高清原图",
			State:        "blocked",
			NeedDecision: true,
			Priority:     "P0",
			Kind:         "decision",
			Product:      "星云笔记",
			Reporter:     "workdeck-example",
			Created:      ts(-90 * time.Minute),
			Updated:      ts(-25 * time.Minute),
			Revision:     2,
			Body:         "默认包含原图会让导出包从 8MB 涨到 120MB；建议默认导出压缩图，并留一个「含原图」勾选项。",
			Issues:       "需要你拍板：默认导出轻量压缩图，还是默认导出全部原图？拍板后 Agent 即可继续实现。",
			Checks: []Check{
				{Text: "确认默认导出策略并落盘选项说明", Done: false},
			},
			History: []Event{
				{At: ts(-90 * time.Minute), Actor: "coordinator", Action: "create", Note: "提交方案取舍"},
				{At: ts(-25 * time.Minute), Actor: "codex", Action: "block", Note: "等待确认导出原图默认策略"},
			},
		},
		{
			ID:       "TODO-000000000000e005",
			Title:    "[P1][星云笔记] 体验「大盘 → 待我验收」10 秒验收闭环",
			State:    "todo",
			Priority: "P1",
			Product:  "星云笔记",
			Order:    1,
			Reporter: "workdeck-example",
			Created:  ts(-40 * time.Minute),
			Updated:  ts(-40 * time.Minute),
			Revision: 1,
			Body:     "点开大盘里的「首屏加载提速」卡片，看一眼验收证据和体验步骤，试试一键验收或退回。",
			History:  []Event{{At: ts(-40 * time.Minute), Actor: "human", Action: "capture", Note: "演示待办"}},
		},
		{
			ID:       "TODO-000000000000e006",
			Title:    "[P2][星云笔记] 熟悉界面后点击大盘顶部「清空示例」开始正式使用",
			State:    "todo",
			Priority: "P2",
			Product:  "星云笔记",
			Order:    2,
			Reporter: "workdeck-example",
			Created:  ts(-2 * time.Hour),
			Updated:  ts(-2 * time.Hour),
			Revision: 1,
			Body:     "所有演示示例均带有专属标识，一键清空绝不会影响你新记录的任何真实待办或想法。",
			History:  []Event{{At: ts(-2 * time.Hour), Actor: "cursor", Action: "capture", Note: "演示待办"}},
		},
		{
			ID:       "IDEA-000000000000e007",
			Title:    "[P2][星云笔记] 支持拖入网页链接自动摘录核心要点",
			State:    "inbox",
			Priority: "P2",
			Product:  "星云笔记",
			Kind:     "idea",
			Reporter: "workdeck-example",
			Created:  ts(-35 * time.Minute),
			Updated:  ts(-35 * time.Minute),
			Revision: 1,
			Body:     "随手把文章链接丢进收集箱，让 AI 自动提炼成 3 条要点并关联到对应产品。",
			History:  []Event{{At: ts(-35 * time.Minute), Actor: "gemini", Action: "capture", Note: "演示想法"}},
		},
		{
			ID:              "IDEA-000000000000e008",
			Title:           "[P1][星云笔记] 建议给共享工作区增加每周自动进展摘要",
			State:           "inbox",
			Priority:        "P1",
			Product:         "星云笔记",
			Kind:            "suggestion",
			SuggestionState: "pending",
			Reporter:        "claude-code",
			Created:         ts(-10 * time.Minute),
			Updated:         ts(-10 * time.Minute),
			Revision:        1,
			Body:            "每周五自动汇总本周已验收任务与阻塞项，方便团队 1 分钟对齐进展。",
			History:         []Event{{At: ts(-10 * time.Minute), Actor: "claude-code", Action: "capture", Note: "外部 AI 建议示例"}},
		},
		{
			ID:             "SCHED-000000000000e009",
			Title:          "[P2][星云笔记] 每周五进展复盘与下周优先级整理",
			State:          "active",
			Priority:       "P2",
			Product:        "星云笔记",
			Reporter:       "workdeck-example",
			Created:        ts(-24 * time.Hour),
			Updated:        ts(-24 * time.Hour),
			Revision:       1,
			ScheduleFields: ScheduleFields{
				ScheduleMode:   "fixed",
				ScheduleSpec:   "weekly@fri 17:00",
				Timezone:       "Asia/Shanghai",
				MissPolicy:     "catch_up_once",
				ScheduleTarget: "todo",
				DispatchMode:   "materialize_only",
				HostTag:        "any",
				NextRunAt:      base.Add(48 * time.Hour).Format(time.RFC3339),
			},
			Body:           "固定日历周期示例（fixed）：每周五 17:00 自动派生 1 条人工复盘待办，汇总本周交付与阻塞决策。",
			History:        []Event{{At: ts(-24 * time.Hour), Actor: "workdeck-example", Action: "schedule.add", Note: "fixed · weekly@fri 17:00"}},
		},
		{
			ID:             "SCHED-000000000000e010",
			Title:          "仓库分支与依赖安全定期巡检",
			State:          "active",
			Priority:       "P3",
			Product:        "星云笔记",
			Reporter:       "workdeck-example",
			Created:        ts(-24 * time.Hour),
			Updated:        ts(-24 * time.Hour),
			Revision:       1,
			ScheduleFields: ScheduleFields{
				ScheduleMode:   "after_completion",
				ScheduleSpec:   "7d",
				Timezone:       "Asia/Shanghai",
				MissPolicy:     "catch_up_once",
				ScheduleTarget: "task",
				DispatchMode:   "materialize_only",
				HostTag:        "any",
				AutoReady:      true,
				NextRunAt:      base.Add(72 * time.Hour).Format(time.RFC3339),
			},
			Checks: []Check{
				{Text: "列出已合并可清理的本地分支与过期依赖", Done: false},
				{Text: "提交只读巡检报告等待人工确认", Done: false},
			},
			Body:    "完成后滚动周期示例（after_completion）：上一轮验收关闭 7 天后才自动派生新一条 auto-ready Agent 任务，避免重复刷屏。",
			History: []Event{{At: ts(-24 * time.Hour), Actor: "workdeck-example", Action: "schedule.add", Note: "after_completion · 7d"}},
		},
	}
}

func (s *Store) seedExamples() (any, error) {
	var toSave []Record
	for _, r := range buildExampleRecords() {
		if _, exists := s.Records[r.ID]; !exists {
			toSave = append(toSave, r)
		}
	}
	if err := s.save(toSave...); err != nil {
		return nil, err
	}
	return map[string]any{
		"seeded":         len(toSave),
		"total_examples": len(exampleRecordIDs),
		"message":        "已载入演示示例数据（随时可一键清空）",
	}, nil
}

func (s *Store) clearExamples() (any, error) {
	removed := 0
	for id := range exampleRecordIDs {
		r, exists := s.Records[id]
		if !exists {
			continue
		}
		fullPath := filepath.Join(s.Dir, filename(r))
		if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		delete(s.Records, id)
		recordCacheMu.Lock()
		delete(recordCache, fullPath)
		recordCacheMu.Unlock()
		removed++
	}
	return map[string]any{
		"removed": removed,
		"message": "已清空全部演示示例数据",
	}, nil
}
