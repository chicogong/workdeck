package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func coordinatedFixture(t *testing.T, pr bool) (string, string, string, Record) {
	t.Helper()
	bare, a, b := setupGitSyncPair(t)
	if pr {
		if err := os.Mkdir(filepath.Join(a, ".github"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a, ".github", "workdeck.json"), []byte(`{"claim_pr":true,"data":["tasks","todos","catalog"]}`), 0600); err != nil {
			t.Fatal(err)
		}
		runGitTest(t, a, "add", ".github/workdeck.json")
		runGitTest(t, a, "commit", "-m", "require review")
	}
	out, err := Dispatch(a, a, Input{Action: "add", Actor: "human", AutoReady: true, Proposal: Proposal{Title: "claim", Body: "check", Criteria: []string{"done"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gitSync(a, "auto"); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, b, "pull", "--ff-only")
	return bare, a, b, out.(Record)
}

func TestSharedConcurrentClaims(t *testing.T) {
	for _, actor := range []string{"runner", "other"} {
		t.Run(actor, func(t *testing.T) {
			bare, a, b, r := coordinatedFixture(t, false)
			type attempt struct {
				dir string
				out any
				err error
			}
			results := make(chan attempt, 2)
			for d, name := range map[string]string{a: "runner", b: actor} {
				go func() {
					out, err := Dispatch(d, d, Input{Action: "claim", ID: r.ID, Actor: name, Revision: r.Revision, HostTag: "same-tag"})
					results <- attempt{d, out, err}
				}()
			}
			ok, pending := 0, 0
			for range 2 {
				x := <-results
				if x.err != nil {
					t.Fatal(x.err)
				}
				switch v := x.out.(type) {
				case confirmedClaim:
					if !v.Confirmed || v.RequestID == "" || runGitTest(t, bare, "rev-parse", "main") != v.Commit {
						t.Fatal(v)
					}
					ok++
				case PendingClaim:
					if v.Confirmed || v.Status != "pending_claim" {
						t.Fatal(v)
					}
					original, err := Dispatch(x.dir, x.dir, Input{Action: "show", ID: r.ID})
					if err != nil || original.(Record).Owner != "" || runGitTest(t, x.dir, "status", "--porcelain") != "" {
						t.Fatal("loser exposed an unconfirmed claim", err)
					}
					pending++
				default:
					t.Fatalf("unexpected %T", v)
				}
			}
			if ok != 1 || pending != 1 {
				t.Fatalf("winners %d, pending %d", ok, pending)
			}
		})
	}
}

func TestPRClaimAndOffline(t *testing.T) {
	bare, a, b, r := coordinatedFixture(t, true)
	in := Input{Action: "claim", ID: r.ID, Actor: "runner", HostTag: "one"}
	before := runGitTest(t, bare, "rev-parse", "main")
	out, err := Dispatch(a, a, in)
	if err != nil {
		t.Fatal(err)
	}
	proposal := out.(PendingClaim)
	if proposal.ProposalRef == "" || proposal.Confirmed || runGitTest(t, bare, "rev-parse", "main") != before {
		t.Fatalf("%+v", proposal)
	}
	again, err := Dispatch(a, a, in)
	if err != nil || again.(PendingClaim).RequestID != proposal.RequestID {
		t.Fatal("retry changed request ID", err)
	}
	runGitTest(t, a, "push", "origin", proposal.ProposalRef+":refs/heads/main")
	runGitTest(t, a, "pull", "--ff-only")
	runGitTest(t, b, "pull", "--ff-only")
	in.RequestID = proposal.RequestID
	confirmed, err := Dispatch(a, a, in)
	if err != nil || !confirmed.(confirmedClaim).Confirmed {
		t.Fatal(confirmed, err)
	}
	other, err := Dispatch(b, b, in)
	if err != nil || other.(PendingClaim).Confirmed {
		t.Fatal("other clone accepted receipt", other, err)
	}
	runGitTest(t, b, "remote", "set-url", "origin", filepath.Join(b, "missing"))
	out, err = Dispatch(b, b, Input{Action: "claim", ID: r.ID, Actor: "runner"})
	if err != nil || out.(PendingClaim).Confirmed {
		t.Fatal(out, err)
	}
	if _, err := Dispatch(b, b, Input{Action: "todo.add", Proposal: Proposal{Body: "local"}}); err != nil {
		t.Fatal(err)
	}
}

func TestSharedPollAndSchedule(t *testing.T) {
	bare, a, b, r := coordinatedFixture(t, false)
	out, err := Dispatch(a, a, Input{Action: "poll", Actor: "runner"})
	if err != nil {
		t.Fatal(err)
	}
	polled, ok := out.(pollResult)
	if !ok || !polled.Confirmed || polled.Task.ID != r.ID {
		t.Fatalf("%+v", out)
	}
	for _, host := range []string{"any", "one"} {
		_, err := Dispatch(a, a, Input{Action: "schedule.add", HostTag: host, Actor: "human", Proposal: Proposal{Title: "daily", Body: "check"}, ScheduleMode: "fixed", ScheduleSpec: "weekly@mon 09:00", Timezone: "UTC", MissPolicy: "catch_up_once", Target: "todo", Now: "2026-12-13T08:00:00Z"})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := gitSync(a, "auto"); err != nil {
		t.Fatal(err)
	}
	tick := func(dir, host string) TickReport {
		t.Helper()
		v, e := Dispatch(dir, dir, Input{Action: "schedule.tick", WithSync: true, HostTag: host, Now: "2026-12-14T10:00:00Z"})
		if e != nil {
			t.Fatal(e)
		}
		return v.(TickReport)
	}
	for _, host := range []string{"", "two", "any"} {
		if v := tick(a, host); v.Triggered != 0 || len(v.HostSkipped) != 2 {
			t.Fatal(v)
		}
	}
	if v := tick(a, "one"); v.Triggered != 1 || len(v.HostSkipped) != 1 || v.SyncError != "" {
		t.Fatal(v)
	}
	if v := tick(b, "one"); v.Triggered != 0 || v.SyncError != "" {
		t.Fatal(v)
	}
	before := runGitTest(t, bare, "rev-parse", "main")
	if _, err := Dispatch(b, b, Input{Action: "todo.add", Proposal: Proposal{Body: "draft"}}); err != nil {
		t.Fatal(err)
	}
	if v := tick(b, "one"); v.SyncError == "" || runGitTest(t, bare, "rev-parse", "main") != before {
		t.Fatal(v)
	}
}

func TestBlockedClaimAndAttachmentBoundaries(t *testing.T) {
	bare, a, _, r := coordinatedFixture(t, false)
	if err := os.WriteFile(filepath.Join(bare, "hooks", "pre-receive"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	out, err := Dispatch(a, a, Input{Action: "claim", ID: r.ID, Actor: "runner"})
	if err != nil || out.(PendingClaim).Confirmed || runGitTest(t, a, "status", "--porcelain") != "" {
		t.Fatal(out, err)
	}
	if err := os.Mkdir(filepath.Join(a, "attachments"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1048576, 1048577, 1048575} {
		if err := os.WriteFile(filepath.Join(a, "attachments", "image.png"), make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := gitSync(a, "commit")
		if size < 1048576 && err != nil || size >= 1048576 && (err == nil || !strings.Contains(err.Error(), "image.png")) {
			t.Fatal(size, err)
		}
	}
}
