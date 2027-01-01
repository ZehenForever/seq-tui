// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

func fixedClock(start time.Time) func() time.Time {
	n := 0
	return func() time.Time { n++; return start.Add(time.Duration(n) * time.Second) }
}

func msg(i int) *pb.ServerMessage {
	return &pb.ServerMessage{Body: &pb.ServerMessage_Pong{Pong: &pb.Pong{Nonce: uint64(i)}}}
}

func dirSize(t *testing.T, dir string) int64 {
	t.Helper()
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// The size cap on one session holds, and says that it was reached.
func TestClientLogStopsAtTheSessionCap(t *testing.T) {
	dir := t.TempDir()
	l, err := OpenClientLog(ClientLogConfig{Dir: dir, MaxSessionBytes: 2000, Now: fixedClock(time.Unix(1_760_000_000, 0))}, ClientLogMeta{Session: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	hook := l.Hook()
	for i := 0; i < 500; i++ {
		hook(nil, msg(i))
		l.Tool(ToolEntry{Tool: "look", Answer: strings.Repeat("a long answer ", 10)})
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	rec, _ := os.ReadFile(filepath.Join(l.Dir(), "record.jsonl"))
	tools, _ := os.ReadFile(filepath.Join(l.Dir(), "tools.jsonl"))
	if got := int64(len(rec) + len(tools)); got > 2000+200 { // the cap, and the one note each file ends with
		t.Errorf("%d bytes written under a 2000 cap", got)
	}
	if !bytes.HasSuffix(rec, []byte("# truncated: the session's size cap was reached\n")) && !bytes.HasSuffix(tools, []byte("cap was reached\"}\n")) {
		t.Errorf("neither file says the cap was reached:\n%s\n%s", rec[max(0, len(rec)-100):], tools[max(0, len(tools)-100):])
	}
	if !bytes.HasPrefix(rec, []byte("# seq session s1\n")) {
		t.Errorf("record.jsonl starts %q", rec[:min(len(rec), 30)])
	}
}

// The directory cap holds: the oldest sessions go first, the new one stays, and
// nothing that is not a session directory is touched.
func TestClientLogDirectoryCapPrunesTheOldestSessions(t *testing.T) {
	dir := t.TempDir()
	clock := fixedClock(time.Unix(1_760_000_000, 0).Add(0))
	other := filepath.Join(dir, "notes")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "keep.txt"), bytes.Repeat([]byte("x"), 5000), 0o600); err != nil {
		t.Fatal(err)
	}
	var made []string
	for i := 0; i < 6; i++ {
		l, err := OpenClientLog(ClientLogConfig{Dir: dir, MaxSessionBytes: 1500, MaxDirBytes: 4000, Now: clock}, ClientLogMeta{Session: "s" + string(rune('a'+i))})
		if err != nil {
			t.Fatal(err)
		}
		hook := l.Hook()
		for j := 0; j < 60; j++ {
			hook(nil, msg(j))
		}
		l.Close()
		made = append(made, filepath.Base(l.Dir()))
	}
	var sessions []string
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.Name() != "notes" {
			sessions = append(sessions, e.Name())
		}
	}
	if len(sessions) == 0 || len(sessions) >= 6 {
		t.Fatalf("sessions left: %v", sessions)
	}
	if last := made[len(made)-1]; sessions[len(sessions)-1] != last {
		t.Errorf("the newest session is not the one left last: %v", sessions)
	}
	if sessions[0] == made[0] {
		t.Errorf("the oldest session survived: %v", sessions)
	}
	if got := dirSize(t, dir) - 5000; got > 4000+1500 {
		t.Errorf("the log directory holds %d bytes under a 4000 cap (+ the newest session)", got)
	}
	if _, err := os.Stat(filepath.Join(other, "keep.txt")); err != nil {
		t.Errorf("a directory that is not a session was removed: %v", err)
	}
}

// No credential reaches a file, however it got into what was written, and the
// server's address is kept without any user info or query.
func TestClientLogScrubsTheCredential(t *testing.T) {
	dir := t.TempDir()
	const secret = "seq_agent_0123456789abcdef"
	l, err := OpenClientLog(ClientLogConfig{Dir: dir, Secrets: []string{secret}}, ClientLogMeta{Session: "s1", Server: "wss://user:pw@host:9/seq/v1?token=" + secret})
	if err != nil {
		t.Fatal(err)
	}
	l.Hook()(nil, &pb.ServerMessage{Body: &pb.ServerMessage_Error{Error: &pb.Error{Message: "bad credential " + secret}}})
	l.Tool(ToolEntry{Tool: "act", Args: []byte(`{"note":"` + secret + `"}`), Answer: "used " + secret})
	l.SetCharacter("aria")
	l.Close()
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			if bytes.Contains(b, []byte(secret)) || bytes.Contains(b, []byte("pw@")) {
				t.Errorf("%s holds a credential:\n%s", p, b)
			}
		}
		return nil
	})
	meta, _ := os.ReadFile(filepath.Join(l.Dir(), "session.json"))
	if !strings.Contains(string(meta), `"server": "wss://host:9/seq/v1"`) || !strings.Contains(string(meta), `"character": "aria"`) {
		t.Errorf("session.json:\n%s", meta)
	}
}
