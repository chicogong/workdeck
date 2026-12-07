#!/usr/bin/env python3
"""Scripted Codex stdio peer for the macOS client contract tests, with synthetic data only."""
import json
import os
import sys
import time
import uuid
from pathlib import Path

state = Path("fixture-history.json")
history = json.loads(state.read_text()) if state.exists() else {}
thread_id = None
turn = None
permission = None


def send(packet):
    print(json.dumps(packet), flush=True)


def notify(method, **params):
    send({"method": method, "params": {"threadId": thread_id, **params}})


def reply(request, **result):
    send({"id": request["id"], "result": result})


def end(answer, status="completed"):
    if answer:
        item = {"type": "agentMessage", "id": "a" + turn["id"], "text": answer}
        notify("item/agentMessage/delta", turnId=turn["id"], itemId=item["id"], delta=answer[:3])
        time.sleep(float(os.environ.get("WORKDECK_TEST_DELTA_DELAY", "0.25")))
        notify("item/agentMessage/delta", turnId=turn["id"], itemId=item["id"], delta=answer[3:])
        notify("item/completed", turnId=turn["id"], item=item)
        turn["items"].append(item)
    turn["status"] = status
    state.write_text(json.dumps(history))
    notify("turn/completed", turn=turn)


for line in sys.stdin:
    r = json.loads(line)
    method = r.get("method")
    p = r.get("params", {})
    if method == "initialize":
        reply(r, userAgent="fixture")
    elif method == "thread/start":
        assert p["sandbox"] == "read-only" and p["approvalPolicy"] == "on-request"
        thread_id = str(uuid.uuid4())
        history[thread_id] = {"id": thread_id, "cwd": p["cwd"], "threadSource": p["threadSource"], "turns": []}
        reply(r, thread=history[thread_id], sandbox={"type":"readOnly"}, approvalsReviewer="user")
    elif method == "thread/name/set":
        history[thread_id]["name"] = p["name"]
        state.write_text(json.dumps(history))
        reply(r)
    elif method in ("thread/resume", "thread/read"):
        thread_id = p["threadId"]
        if thread_id not in history:
            send({"id":r["id"], "error":{"code":-32602,"message":"unknown fixture thread"}})
        else:
            if method == "thread/resume":
                assert p["cwd"] == history[thread_id]["cwd"]
            reply(r, thread=history[thread_id], sandbox={"type":"readOnly"}, approvalsReviewer="user")
    elif method == "turn/start":
        assert p["threadId"] == thread_id
        message = p["input"][0]["text"]
        item = {"type":"userMessage", "id": str(uuid.uuid4()), "content":p["input"]}
        turn = {"id":str(uuid.uuid4()), "status":"inProgress", "items":[item]}
        history[thread_id]["turns"].append(turn)
        reply(r,turn=turn)
        notify("turn/started",turn=turn)
        notify("item/completed",turnId=turn["id"],item=item)
        if message == "first":
            reasoning = {"type": "reasoning", "id": "summary", "summary": []}
            notify("item/started", turnId=turn["id"], item=reasoning)
            notify("item/reasoning/summaryTextDelta", turnId=turn["id"], itemId="summary", summaryIndex=0, delta="检查")
            time.sleep(0.20)
            notify("item/reasoning/summaryTextDelta", turnId=turn["id"], itemId="summary", summaryIndex=0, delta="资料")
            reasoning["summary"] = ["检查资料"]
            notify("item/completed", turnId=turn["id"], item=reasoning)
            turn["items"].append(reasoning)
            command = {"type":"commandExecution","id":"cmd","command":"workdeck catalog","status":"inProgress"}
            notify("item/started",turnId=turn["id"],item=command)
            notify("item/commandExecution/outputDelta",turnId=turn["id"],itemId="cmd",delta="sample")
            time.sleep(0.20)
            command.update(status="completed", aggregatedOutput="sample index", exitCode=0)
            notify("item/completed",turnId=turn["id"],item=command)
            turn["items"].append(command)
        if message in ("command", "file", "permissions"):
            permission = message
            rpc = {"command":"item/commandExecution/requestApproval","file":"item/fileChange/requestApproval","permissions":"item/permissions/requestApproval"}[message]
            send({"id":"approval-1","method":rpc,"params":{"threadId":thread_id,"turnId":turn["id"],"itemId":"tool","reason":"fixture only", **({"permissions":{"network":{"enabled":True}}} if message=="permissions" else {"command":"echo demo"})}})
        elif message != "interrupt":
            end("reply " + str(len(history[thread_id]["turns"])))
    elif method == "turn/interrupt":
        reply(r)
        end("", "interrupted")
    elif r.get("id") == "approval-1":
        result = r["result"]
        if permission=="permissions":
            end("granted" if result["permissions"] else "declined")
        else:
            assert result["decision"] in ["accept","decline"]
            end(result["decision"])
