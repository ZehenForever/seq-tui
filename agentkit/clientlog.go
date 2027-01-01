// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The client's own log of a play session. One directory for each session:
//
//	record.jsonl  every message the server sent, one protobuf-JSON ServerMessage
//	              a line: the format of seq-tui's -record, so seq-tui -replay
//	              draws it. Lines starting with # are comments (the session id
//	              heads the file).
//	tools.jsonl   one line for each tool call a coding agent made: its name,
//	              arguments, short answer, start and end, and the intents it sent
//	session.json  the session id, server, character and versions
//
// It is kept on the player's machine and goes nowhere unless the player shares
// it. A size cap bounds each session and the whole directory (the oldest
// sessions go first). No line holds a credential: the secrets named in the
// config are scrubbed from whatever is written.

// Defaults for ClientLogConfig.
const (
	DefaultClientLogSessionBytes = 32 << 20
	DefaultClientLogDirBytes     = 256 << 20
)

// ClientLogConfig says where and how much to log.
type ClientLogConfig struct {
	Dir string
	// MaxSessionBytes caps one session's files; MaxDirBytes caps Dir. Zero is
	// the default.
	MaxSessionBytes int64
	MaxDirBytes     int64
	// Secrets are values that must never reach a file (the credential): any
	// occurrence is replaced by [redacted].
	Secrets []string
	// Now is the clock for names and times; nil is time.Now.
	Now func() time.Time
}

// ClientLogMeta is what session.json says of the session.
type ClientLogMeta struct {
	Session   string            `json:"session"`
	Server    string            `json:"server,omitempty"`
	Character string            `json:"character,omitempty"`
	Client    string            `json:"client,omitempty"`
	Versions  map[string]string `json:"versions,omitempty"`
	Started   string            `json:"started,omitempty"`
	Ended     string            `json:"ended,omitempty"`
}

// ToolEntry is one tool call, a line of tools.jsonl.
type ToolEntry struct {
	Tool    string
	Args    json.RawMessage
	Answer  string
	Error   bool
	Start   time.Time
	End     time.Time
	Intents []string
}

// ClientLog writes one session's directory.
type ClientLog struct {
	cfg  ClientLogConfig
	dir  string
	meta ClientLogMeta

	mu        sync.Mutex
	record    *os.File
	tools     *os.File
	bytes     int64
	capped    bool
	closed    bool
	secrets   [][]byte
	lastError error
}

// OpenClientLog makes the session's directory under cfg.Dir, after pruning the
// directory's oldest sessions to make room.
func OpenClientLog(cfg ClientLogConfig, meta ClientLogMeta) (*ClientLog, error) {
	if cfg.Dir == "" {
		return nil, errors.New("clientlog: no directory")
	}
	if cfg.MaxSessionBytes <= 0 {
		cfg.MaxSessionBytes = DefaultClientLogSessionBytes
	}
	if cfg.MaxDirBytes <= 0 {
		cfg.MaxDirBytes = DefaultClientLogDirBytes
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if meta.Session == "" {
		return nil, errors.New("clientlog: no session id")
	}
	meta.Server = scrubURL(meta.Server)
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, err
	}
	now := cfg.Now().UTC()
	name := now.Format("20060102-150405") + "-" + safeName(meta.Session)
	dir := filepath.Join(cfg.Dir, name)
	if err := pruneClientLogs(cfg, dir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	l := &ClientLog{cfg: cfg, dir: dir, meta: meta}
	for _, s := range cfg.Secrets {
		if s != "" {
			l.secrets = append(l.secrets, []byte(s))
		}
	}
	l.meta.Started = now.Format(time.RFC3339)
	var err error
	if l.record, err = os.OpenFile(filepath.Join(dir, "record.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
		return nil, err
	}
	if l.tools, err = os.OpenFile(filepath.Join(dir, "tools.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
		l.record.Close()
		return nil, err
	}
	l.writeRecord([]byte("# seq session " + meta.Session + "\n"))
	if err := l.writeMeta(); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Dir is the session's directory.
func (l *ClientLog) Dir() string { return l.dir }

// Session is the play-session id the log is of.
func (l *ClientLog) Session() string { return l.meta.Session }

// safeName keeps a session id usable as a directory name.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

// scrubURL drops anything in a URL that is not the place: user info, the query
// and the fragment.
func scrubURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return s
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

func (l *ClientLog) scrub(b []byte) []byte {
	for _, s := range l.secrets {
		b = bytes.ReplaceAll(b, s, []byte("[redacted]"))
	}
	return b
}

// room says whether n more bytes fit the session's cap; the first that does
// not marks the end of the log.
func (l *ClientLog) room(n int, f *os.File) bool {
	if l.capped {
		return false
	}
	if l.bytes+int64(n) > l.cfg.MaxSessionBytes {
		l.capped = true
		note := "# truncated: the session's size cap was reached\n"
		if f == l.tools {
			note = `{"truncated":true,"note":"the session's size cap was reached"}` + "\n"
		}
		_, _ = f.WriteString(note)
		return false
	}
	return true
}

func (l *ClientLog) write(f *os.File, b []byte) {
	b = l.scrub(b)
	if l.closed || !l.room(len(b), f) {
		return
	}
	if _, err := f.Write(b); err != nil {
		l.lastError = err
		return
	}
	l.bytes += int64(len(b))
}

func (l *ClientLog) writeRecord(b []byte) { l.write(l.record, b) }

// Hook is the MessageHook that records every server message (Config.OnMessage).
// A frame that is not a protocol message is not recorded.
func (l *ClientLog) Hook() MessageHook {
	return func(raw []byte, m *pb.ServerMessage) {
		if m == nil {
			return
		}
		b, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(m)
		if err != nil {
			return
		}
		var buf bytes.Buffer
		if err := json.Compact(&buf, b); err != nil {
			return
		}
		buf.WriteByte('\n')
		l.mu.Lock()
		defer l.mu.Unlock()
		l.writeRecord(buf.Bytes())
	}
}

// Tool appends one tool call to tools.jsonl.
func (l *ClientLog) Tool(e ToolEntry) {
	line := struct {
		Session string          `json:"session"`
		Tool    string          `json:"tool"`
		Args    json.RawMessage `json:"args,omitempty"`
		Answer  string          `json:"answer"`
		Error   bool            `json:"error,omitempty"`
		Start   string          `json:"start"`
		End     string          `json:"end"`
		Intents []string        `json:"intents,omitempty"`
	}{l.meta.Session, e.Tool, e.Args, shortAnswer(e.Answer), e.Error,
		e.Start.UTC().Format(time.RFC3339Nano), e.End.UTC().Format(time.RFC3339Nano), e.Intents}
	if len(line.Args) > 0 && !json.Valid(line.Args) {
		line.Args = nil
	}
	b, err := json.Marshal(line)
	if err != nil {
		return
	}
	b = append(b, '\n')
	l.mu.Lock()
	defer l.mu.Unlock()
	l.write(l.tools, b)
}

// shortAnswer is an answer on one line, cut at 400 characters.
func shortAnswer(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(strings.TrimSpace(s), "\n", " | ")), " ")
	if r := []rune(s); len(r) > 400 {
		return string(r[:400]) + "..."
	}
	return s
}

// SetCharacter notes the character played in session.json.
func (l *ClientLog) SetCharacter(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.meta.Character != id {
		l.meta.Character = id
		_ = l.writeMeta()
	}
}

func (l *ClientLog) writeMeta() error {
	b, err := json.MarshalIndent(l.meta, "", "  ")
	if err != nil {
		return err
	}
	b = append(l.scrub(b), '\n')
	tmp := filepath.Join(l.dir, ".session.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(l.dir, "session.json"))
}

// Err is the last write error, if any; a log that cannot be written is not
// worth stopping the game for.
func (l *ClientLog) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lastError
}

// Close ends the log.
func (l *ClientLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	l.meta.Ended = l.cfg.Now().UTC().Format(time.RFC3339)
	err := l.writeMeta()
	l.record.Close()
	l.tools.Close()
	return err
}

// pruneClientLogs removes the oldest session directories of cfg.Dir until
// there is room for a new session of the cap's size, keeping keep. Only
// directories that hold a session.json are ever removed.
func pruneClientLogs(cfg ClientLogConfig, keep string) error {
	ents, err := os.ReadDir(cfg.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	type sess struct {
		path string
		size int64
	}
	var all []sess
	var total int64
	for _, e := range ents {
		p := filepath.Join(cfg.Dir, e.Name())
		if !e.IsDir() || p == keep {
			continue
		}
		if _, err := os.Stat(filepath.Join(p, "session.json")); err != nil {
			continue
		}
		var size int64
		_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if info, err := d.Info(); err == nil {
					size += info.Size()
				}
			}
			return nil
		})
		all = append(all, sess{p, size})
		total += size
	}
	sort.Slice(all, func(i, j int) bool { return all[i].path < all[j].path }) // names start with the start time
	for _, s := range all {
		if total+cfg.MaxSessionBytes <= cfg.MaxDirBytes {
			break
		}
		if err := os.RemoveAll(s.path); err != nil {
			return fmt.Errorf("clientlog: pruning %s: %w", s.path, err)
		}
		total -= s.size
	}
	return nil
}
