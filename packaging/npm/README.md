# WorkDeck CLI

WorkDeck gives coding agents that use different tools a shared, local Markdown task queue. One worker claims each task. The person reviewing a delivery gets the result, evidence and steps to try it. The CLI and Mac app read the same files.

## Try a private example

Install the development preview from npm or install the release tarball with `npm install -g ./workdeck-VERSION.tgz`. The CLI runs on macOS and Linux, on arm64 and x86_64. It includes the native binaries and both role skills.

```sh
npm install -g workdeck@dev
demo=$(mktemp -d)
workdeck --dir "$demo" init
workdeck --dir "$demo" inbox add --body "Let a reader save a coastal walk offline."
workdeck --dir "$demo" brief
```

Run `workdeck workspace.paths` to locate the normal workspace. A coordinator reviews ideas and opens specific tasks. Each worker can run `workdeck poll --actor NAME` from its own scheduler. Start work only when the result is `claimed`. Submit the checklist, evidence and steps for a person to verify. Agents on the same machine must use the same data directory.

Read the shared handoff protocol with `workdeck workflow`. Use `workdeck skills.show --title workspace-coordinator` or `workdeck skills.show --title workspace-worker` for a bundled role.

Use `workdeck help` for the CLI and `workdeck serve` for the local browser interface. The native Mac app is available as a separate release. Desktop handoff and Finder actions require macOS. The preview UI is in Chinese.

## 中文

WorkDeck 让多个工具共用本机任务池。主 Agent 整理想法，执行者领取已开放的任务，交付时附上证据和体验步骤，由人确认。上面的命令在临时目录运行。独立工作区可通过 `--dir` 指定，首次使用先运行 `init`。两个 Skill 随包提供，可用 `skills.status` 查看安装状态。
