package workspace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalModelOnlyProposes(t *testing.T) {
	dir := t.TempDir()
	if e := initDir(dir); e != nil {
		t.Fatal(e)
	}
	value, e := Dispatch(dir, dir, Input{Action: "inbox.add", Proposal: Proposal{Body: "先验证，再安排开发"}})
	if e != nil {
		t.Fatal(e)
	}
	idea := value.(Record)
	pack := Pack{Idea: idea.ID, Tasks: []Proposal{{Title: "验证", Body: "确认范围", Criteria: []string{"有可回读结果"}}}}
	b, _ := json.Marshal(pack)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = w.Write([]byte(`{"models":[{"name":"test-local"}]}`))
			return
		}
		var input struct {
			Model    string
			Messages []map[string]string
		}
		if e := json.NewDecoder(r.Body).Decode(&input); e != nil || input.Model != "test-local" || len(input.Messages) != 1 {
			t.Error("invalid local model contract")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": string(b)}})
	}))
	defer mock.Close()
	names, e := localModel(dir, Input{Action: "models"}, mock.URL)
	if e != nil || len(names.([]string)) != 1 {
		t.Fatal(names, e)
	}
	result, e := localModel(dir, Input{Action: "suggest", ID: idea.ID, Note: "test-local"}, mock.URL)
	if e != nil || result.(Pack).Idea != idea.ID {
		t.Fatal(result, e)
	}
	tasks, e := Dispatch(dir, dir, Input{Action: "list"})
	if e != nil || len(tasks.([]Record)) != 0 {
		t.Fatal("provider published without selection")
	}
}
