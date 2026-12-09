package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const ollama = "http://127.0.0.1:11434"

func localModel(dir string, in Input, base string) (any, error) {
	client := http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if in.Action == "models" {
		client.Timeout = 3 * time.Second
		resp, e := client.Get(base + "/api/tags")
		if e != nil {
			return nil, errors.New("未连接本机 Ollama，可复制整理提示词交给常用 AI")
		}
		defer resp.Body.Close()
		var list struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&list) != nil {
			return nil, errors.New("本机模型列表不可用")
		}
		names := []string{}
		for _, m := range list.Models {
			names = append(names, m.Name)
		}
		return names, nil
	}
	if in.Note == "" {
		return nil, errors.New("请选择本机已安装的模型")
	}
	prompt, e := withStore(dir, func(s *Store) (any, error) { return s.run(Input{Action: "inbox.prompt", ID: in.ID}) })
	if e != nil {
		return nil, e
	}
	payload, _ := json.Marshal(map[string]any{"model": in.Note, "stream": false, "format": "json", "messages": []map[string]any{{"role": "user", "content": prompt}}})
	resp, e := client.Post(base+"/api/chat", "application/json", bytes.NewReader(payload))
	if e != nil {
		return nil, errors.New("无法完成本机模型请求")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("本机模型返回 HTTP %d", resp.StatusCode)
	}
	var out struct{ Message struct{ Content string } }
	if e = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out); e != nil {
		return nil, e
	}
	var pack Pack
	if e = json.Unmarshal([]byte(out.Message.Content), &pack); e != nil {
		return nil, errors.New("模型未返回可解析的 JSON 任务包")
	}
	if pack.Idea != in.ID {
		return nil, errors.New("模型返回的想法编号不匹配")
	}
	if len(pack.Tasks) == 0 {
		return pack, nil
	}
	_, e = withStore(dir, func(s *Store) (any, error) { return s.run(Input{Action: "inbox.preview", ID: in.ID, Pack: &pack}) })
	return pack, e
}
