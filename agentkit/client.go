// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
	"github.com/ZehenForever/seq-tui/protocol/wire"
)

// ProtocolVersion is the version the toolkit speaks (wire.Version).
const ProtocolVersion = wire.Version

// Client is one connection to the gateway. A reader goroutine keeps everything the
// server says; the Wait methods block until the log satisfies a condition.
type Client struct {
	url  string
	tls  *tls.Config
	conn *websocket.Conn
	hook MessageHook

	// wmu is held across everything a message needs to be on the wire: for an
	// intent, its body (where a caller marks it pending) and the write. A
	// message another goroutine writes after seeing that mark therefore
	// follows the intent on the connection.
	wmu      sync.Mutex
	mu       sync.Mutex
	changed  chan struct{} // closed and replaced on every change
	welcome  *pb.Welcome
	classRes map[string]string // each class's resource, from the welcome
	snapshot *pb.Snapshot
	// snaps are the last snapshotKeep snapshots taken, each with the number of
	// events the log held when it arrived; snapsBase is how many came before
	// the first one kept. A client that follows the stream reads them with
	// FeedSnapshots, to deliver each in its place among the events.
	snaps     []SnapshotAt
	snapsBase int
	// deltas are the last deltaKeep self-view deltas, placed as snaps are,
	// for FeedDeltas.
	deltas     []DeltaAt
	deltasBase int
	created    *pb.CharacterCreated
	bodyDone   *pb.BodyChanged
	hairDone   *pb.HairChanged
	faceDone   *pb.FaceChanged
	meter      *pb.UnattendedMeter // the account's unattended budget, as last told
	list       *pb.CharacterList
	events     []*pb.Event // distinct events, in arrival order: the last of them (bounds.go)
	// evBase is how many events have been dropped from the front of events;
	// handoffs are the handoff events among them (HandoffEvents).
	evBase   int
	handoffs []*pb.Event
	// visits are the runs of the log that share one numbering: event numbers
	// restart when the character crosses into another space, so a number
	// alone does not say whether an event came before another.
	visits  []visit
	results map[string]*pb.IntentResult
	errs    []*pb.Error
	// cuts are the texts of the UNAUTHENTICATED errors the server sent (a refused
	// login, a revoked credential, a game master's cut); cutsTaken is how many
	// of them the Agent has already taken.
	cuts      []string
	cutsTaken int
	messages  int
	// frames counts the tick frames received.
	frames int
	// features are the ones hello asks for (SetFeatures).
	features []string
	closed   bool
	closeErr error
	// unselected: the server said the session has no character in play
	// (not_selected, to an intent) since the last snapshot. A crossing the
	// server refused leaves a session so: no intent is answered
	// until the character is selected again.
	unselected bool
	replica    *Replica
	zone       *pb.ZoneMap // the latest zone map
	// last is the number of the last event applied (or the snapshot's seq):
	// the character's stream number. Events must arrive as last+1.
	last uint64
	// faults are the departures from exactly-once the client saw: a repeated
	// event, or a gap in the numbers.
	faults []string
	pongs  []uint64
	seq    uint64
	idn    int
	sent   []string // the intent ids sent, a resend included: the last of them (bounds.go)
	// sentBase is how many ids have been dropped from the front of sent.
	sentBase int
	soc      socialState
	// started is the session id the server made for a select that named none;
	// sessionsReply the latest answer to a sessions request.
	started       string
	sessionsReply *pb.SessionsReply
	// queuedFor is the character whose select the login queue held when the
	// caller stopped waiting (QueuedError): a select of it again waits on.
	queuedFor string
}

// MessageHook sees every message the server sends on a connection, as it
// arrives and before the client acts on it: the raw frame, and the message it
// decodes to (nil if the frame is not a protocol message). It runs on the
// connection's reader, one message at a time and in arrival order, so it should
// return quickly; it may call the Client's methods. A client like the TUI
// records and shows every message while the toolkit keeps the connection, the
// reconnects and the resume.
type MessageHook func(raw []byte, m *pb.ServerMessage)

// Dial opens a connection to the gateway at url (wss://host:port/seq/v1).
func Dial(ctx context.Context, url string, cfg *tls.Config) (*Client, error) {
	return DialHooked(ctx, url, cfg, nil)
}

// DialHooked is Dial with a hook that sees every message from the first (the
// welcome) on. A nil hook is Dial.
func DialHooked(ctx context.Context, url string, cfg *tls.Config, hook MessageHook) (*Client, error) {
	conn, err := dialWebSocket(ctx, url, cfg)
	if err != nil {
		return nil, err
	}
	c := &Client{url: url, tls: cfg, conn: conn, changed: make(chan struct{}), results: map[string]*pb.IntentResult{}, hook: hook, features: slices.Clone(DefaultFeatures)}
	go c.read()
	return c, nil
}

func (c *Client) read() {
	for {
		typ, b, err := c.conn.Read(context.Background())
		if err != nil {
			c.mu.Lock()
			c.closed, c.closeErr = true, err
			c.wake()
			c.mu.Unlock()
			return
		}
		var m pb.ServerMessage
		decoded := typ == websocket.MessageBinary && proto.Unmarshal(b, &m) == nil
		if c.hook != nil {
			if decoded {
				c.hook(b, &m)
			} else {
				c.hook(b, nil)
			}
		}
		if !decoded {
			c.mu.Lock()
			c.errs = append(c.errs, &pb.Error{Code: pb.ErrorCode_ERROR_CODE_BAD_MESSAGE, Message: "the server sent something that is not a protocol message"})
			c.wake()
			c.mu.Unlock()
			continue
		}
		c.mu.Lock()
		c.messages++
		switch body := m.GetBody().(type) {
		case *pb.ServerMessage_Welcome:
			c.welcome = body.Welcome
			c.classRes = map[string]string{}
			for _, ci := range body.Welcome.GetClasses() {
				c.classRes[ci.GetId()] = ci.GetResource()
			}
		case *pb.ServerMessage_CharacterCreated:
			c.created = body.CharacterCreated
		case *pb.ServerMessage_BodyChanged:
			c.bodyDone = body.BodyChanged
		case *pb.ServerMessage_HairChanged:
			c.hairDone = body.HairChanged
		case *pb.ServerMessage_FaceChanged:
			c.faceDone = body.FaceChanged
		case *pb.ServerMessage_CharacterList:
			c.list = body.CharacterList
		case *pb.ServerMessage_Unattended:
			c.meter = body.Unattended
		case *pb.ServerMessage_Snapshot:
			c.unselected = false
			c.onSnapshot(body.Snapshot)
		case *pb.ServerMessage_Status:
			c.soc.apply(&m)
			if c.replica != nil {
				c.replica.Status = body.Status.GetStatus()
			}
		case *pb.ServerMessage_ZoneMap:
			c.zone = body.ZoneMap
			if c.replica != nil && c.replica.Space == body.ZoneMap.GetSpace() {
				c.replica.Map = body.ZoneMap
			}
		case *pb.ServerMessage_Event:
			c.onEvent(body.Event)
		case *pb.ServerMessage_TickFrame:
			c.onFrame(body.TickFrame)
		case *pb.ServerMessage_CrowdCount:
			c.onCrowd(body.CrowdCount.GetCrowd())
		case *pb.ServerMessage_SessionStarted:
			c.started = body.SessionStarted.GetSession()
		case *pb.ServerMessage_Sessions:
			c.sessionsReply = body.Sessions
		case *pb.ServerMessage_Pong:
			c.pongs, _ = keepLast(append(c.pongs, body.Pong.GetNonce()), faultKeep)
		case *pb.ServerMessage_IntentResult:
			c.results[body.IntentResult.GetIntentId()] = body.IntentResult
		case *pb.ServerMessage_Error:
			c.errs = append(c.errs, body.Error)
			if body.Error.GetCode() == pb.ErrorCode_ERROR_CODE_NOT_SELECTED {
				c.unselected = true
			}
			if body.Error.GetCode() == pb.ErrorCode_ERROR_CODE_UNAUTHENTICATED && body.Error.GetMessage() != "" {
				c.cuts = append(c.cuts, body.Error.GetMessage())
			}
		default:
			c.soc.apply(&m)
		}
		c.wake()
		c.mu.Unlock()
	}
}

// onSnapshot takes a snapshot: the replica is built afresh from it. The caller
// holds c.mu.
func (c *Client) onSnapshot(snap *pb.Snapshot) {
	c.snapshot = snap
	c.soc.queue = "" // (in the world: no longer in line)
	c.snaps = append(c.snaps, SnapshotAt{After: c.evEnd(), Snapshot: snap})
	if len(c.snaps) > snapshotKeep {
		c.snapsBase += len(c.snaps) - snapshotKeep
		c.snaps = append([]SnapshotAt(nil), c.snaps[len(c.snaps)-snapshotKeep:]...)
	}
	prev := c.replica
	c.replica = newReplica(snap)
	c.replica.ControlWords = c.welcome.GetControlWords() // (the server's words for who drives a character)
	if prev != nil && prev.Round != nil && prev.Space == snap.GetSpace() {
		// A snapshot does not carry the round; the one the character was
		// told of still stands in the same space.
		c.replica.Round = prev.Clone().Round
	}
	if prev != nil && prev.Space == snap.GetSpace() {
		// Nor does it carry what an NPC last said or a world event last
		// announced: those come from events alone.
		c.replica.Dialogues, c.replica.WorldEvents = maps.Clone(prev.Dialogues), maps.Clone(prev.WorldEvents)
		// A preview, too, is told by an event alone: the
		// Rekindling's, a boon's and an Echo's alike.
		c.replica.RekindlePreview, c.replica.BoonPreview, c.replica.EchoPreview = prev.RekindlePreview, prev.BoonPreview, prev.EchoPreview
	}
	c.last = snap.GetSeq()
	if v := c.visit(); v == nil || v.space != snap.GetSpace() || snap.GetSeq() < v.last {
		// Another space, or the numbering began again (a fresh select
		// after the server lost the session): another visit.
		c.beginVisit(snap.GetSpace(), snap.GetSeq())
	} else {
		c.visitNumbered(snap.GetSeq())
	}
	if c.zone != nil && c.zone.GetSpace() != snap.GetSpace() {
		c.zone = nil // the map of the space the character left
	}
	c.replica.Map = c.zone
	c.replica.Status = c.soc.status
}

// onEvent takes an event. The caller holds c.mu.
func (c *Client) onEvent(ev *pb.Event) {
	if sc, ok := ev.GetBody().(*pb.Event_SpaceChanged); ok {
		// A crossing is announced before the new space's snapshot,
		// as the first number of the new space's stream or outside the
		// numbering of either (seq 0): a new visit begins with it.
		c.beginVisit(sc.SpaceChanged.GetSpace(), ev.GetSeq())
		// The new space numbers the character's chat from 1 again: a
		// number of the space left would name, in the new one, lines never
		// received, so a resume there names none until a line of its own comes.
		c.soc.lastChat = 0
		c.addEvent(ev)
		if c.replica != nil {
			c.replica.Apply(ev)
		}
		return
	}
	// The stream is numbered per character and a resume repeats
	// nothing: each event is the next number, exactly.
	if n := ev.GetSeq(); n != c.last+1 {
		c.faults, _ = keepLast(append(c.faults, fmt.Sprintf("event %d after %d", n, c.last)), faultKeep)
	}
	c.last = max(c.last, ev.GetSeq())
	c.visitNumbered(ev.GetSeq())
	c.addEvent(ev)
	if c.replica != nil {
		c.replica.Apply(ev)
	}
}

// onFrame takes a tick frame as the messages it stands for, in their
// order: the events, each numbered from the base, then the snapshot or the
// deltas, then the results and the door states. The caller holds c.mu.
func (c *Client) onFrame(f *pb.TickFrame) {
	c.frames++
	for i, ev := range f.GetEvents() {
		ev.Seq = f.GetBaseSeq() + uint64(i)
		c.onEvent(ev)
	}
	if s := f.GetSnapshot(); s != nil {
		c.onSnapshot(s)
	}
	for _, d := range f.GetDeltas() {
		if c.replica != nil {
			c.replica.ApplyDelta(d)
		}
		c.deltas = append(c.deltas, DeltaAt{After: c.evEnd(), Delta: d})
		if len(c.deltas) > deltaKeep {
			c.deltasBase += len(c.deltas) - deltaKeep
			c.deltas = append([]DeltaAt(nil), c.deltas[len(c.deltas)-deltaKeep:]...)
		}
	}
	for _, r := range f.GetResults() {
		c.results[r.GetIntentId()] = r
	}
	if f.Crowd != nil { // (sent only when it changed: absent, it stands)
		c.onCrowd(f.GetCrowd())
	}
}

// onCrowd takes a new crowd count, from a frame or, without tick
// frames, a CrowdCount. The caller holds c.mu.
func (c *Client) onCrowd(n uint32) {
	if c.replica != nil {
		c.replica.Crowd = int(n)
	}
}

// wake tells every waiter the log changed. Callers hold c.mu.
func (c *Client) wake() {
	close(c.changed)
	c.changed = make(chan struct{})
}

// wait blocks until pred (called with the log locked) holds, the connection
// ends, or ctx is done. A closed connection is an error unless allowClosed.
func (c *Client) wait(ctx context.Context, what string, allowClosed bool, pred func() bool) error {
	for {
		c.mu.Lock()
		ok, ch, closed, cerr := pred(), c.changed, c.closed, c.closeErr
		c.mu.Unlock()
		switch {
		case ok:
			return nil
		case closed && !allowClosed:
			return fmt.Errorf("waiting for %s: the connection ended: %v", what, cerr)
		case closed:
			return fmt.Errorf("waiting for %s: the connection ended", what)
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return fmt.Errorf("waiting for %s: %w", what, ctx.Err())
		}
	}
}

func (c *Client) send(ctx context.Context, m *pb.ClientMessage) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return c.write(ctx, m)
}

// write writes a message; the caller holds wmu.
func (c *Client) write(ctx context.Context, m *pb.ClientMessage) error {
	b, err := proto.Marshal(m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.conn.Write(ctx, websocket.MessageBinary, b); err != nil {
		return &SendError{err}
	}
	return nil
}

// SendError is a message that could not be written: the connection is
// probably gone.
type SendError struct{ Err error }

func (e *SendError) Error() string { return "sending: " + e.Err.Error() }
func (e *SendError) Unwrap() error { return e.Err }

// SetFeatures sets the optional behaviours hello asks for (wire.Feature...):
// none unless set (FeatureTakenOver is always asked for). Set before Hello.
func (c *Client) SetFeatures(features ...string) {
	c.mu.Lock()
	c.features = slices.Clone(features)
	c.mu.Unlock()
}

// Features are the ones hello asks for.
func (c *Client) Features() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.features)
}

// Frames is how many tick frames have been received.
func (c *Client) Frames() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.frames
}

// DefaultFeatures are the features a Client asks for in hello when SetFeatures
// was not called on it: none, so that a program built on the toolkit speaks
// the protocol of old until it chooses otherwise. A program that wants tick
// frames or another feature sets them at start (SetFeatures).
var DefaultFeatures []string

// withTakenOver is features with FeatureTakenOver added: every agentkit
// connection ends at a TakenOver and does not resume (cuts.go), so hello always
// says so, whatever SetFeatures chose.
func withTakenOver(features []string) []string {
	if slices.Contains(features, FeatureTakenOver) {
		return features
	}
	return append(slices.Clone(features), FeatureTakenOver)
}

// Hello presents the credential and waits for the welcome.
func (c *Client) Hello(ctx context.Context, credential string) (*pb.Welcome, error) {
	return c.HelloAs(ctx, credential, "")
}

// HelloAs is Hello with the label the client gives of itself, for the server's
// session log: "seq-mcp/0.3". It is never shown to other players.
func (c *Client) HelloAs(ctx context.Context, credential, client string) (*pb.Welcome, error) {
	c.mu.Lock()
	features := withTakenOver(c.features)
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Hello{Hello: &pb.Hello{ProtocolVersion: ProtocolVersion, Credential: credential, Client: client, Features: features}}}); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, "welcome", false, func() bool { return c.welcome != nil || len(c.errs) > 0 }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.welcome == nil {
		if e := c.errs[0]; e.GetCode() == pb.ErrorCode_ERROR_CODE_UNAUTHENTICATED && e.GetMessage() != "" {
			return nil, fmt.Errorf("hello refused: %s", e.GetMessage())
		}
		return nil, fmt.Errorf("hello refused: %v", c.errs[0])
	}
	return c.welcome, nil
}

// Welcome is the server's welcome, or nil before it.
func (c *Client) Welcome() *pb.Welcome {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.welcome
}

// CreateCharacter makes a character of the account: a name and a
// class, human only. It waits for the answer: the new character's id, or
// the refusal and its reason.
func (c *Client) CreateCharacter(ctx context.Context, name, class string) (*pb.CharacterCreated, error) {
	return c.CreateCharacterBody(ctx, name, class, pb.BodyType_BODY_TYPE_UNSPECIFIED)
}

// CreateCharacterBody is CreateCharacter with a body, female or male:
// the server's own default (male) for the unspecified one, and refused
// "unknown_body" for one the welcome's bodies do not list.
func (c *Client) CreateCharacterBody(ctx context.Context, name, class string, body pb.BodyType) (*pb.CharacterCreated, error) {
	return c.CreateCharacterWith(ctx, &pb.CreateCharacter{Name: name, Class: class, BodyType: body})
}

// CreateCharacterWith is CreateCharacter with every choice the message carries: the body
// and the hair style and colour (empty is the default, an id the welcome does not list is
// refused "unknown_style" or "unknown_colour").
func (c *Client) CreateCharacterWith(ctx context.Context, m *pb.CreateCharacter) (*pb.CharacterCreated, error) {
	c.mu.Lock()
	c.created, c.errs = nil, nil
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_CreateCharacter{CreateCharacter: m}}); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, "the new character", false, func() bool { return c.created != nil || len(c.errs) > 0 }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.created == nil {
		return nil, fmt.Errorf("create refused: %s", createRefusal(c.errs[0]))
	}
	return c.created, nil
}

// ChangeBody changes the body of one of the account's own characters, the owner's one free
// change, and waits for the answer: the body it has now, or the refusal and why. Sending it again after
// a lost answer is safe: a change already made is answered, and no second choice is used.
func (c *Client) ChangeBody(ctx context.Context, character string, body pb.BodyType) (*pb.BodyChanged, error) {
	c.mu.Lock()
	c.bodyDone, c.errs = nil, nil
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ChangeBody{ChangeBody: &pb.ChangeBody{Character: character, BodyType: body}}}); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, "the change of body", false, func() bool { return c.bodyDone != nil || len(c.errs) > 0 }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bodyDone == nil {
		return nil, fmt.Errorf("body change refused: %s", bodyRefusal(c.errs[0]))
	}
	return c.bodyDone, nil
}

// bodyRefusals say what the reasons of a refused change_body mean.
var bodyRefusals = map[string]string{
	"not_permitted": "only the owner may change a character's body: a credential that was issued for a character, and did not create it, may play it but not change its body",
	"unknown_body":  "this server does not offer that body; the welcome's bodies list the ones it does",
	"same_body":     "the character has that body already",
	"switch_closed": "this server offers only one body, so there is nothing to change to",
	"in_play":       "the character is in play; its body can be changed only when it is not",
	"used":          "the one free change of body has been used",
	"try_again":     "the character was saved at that moment; try again",
}

// ChangeHair changes the hair of one of the account's own characters: free, any number of
// times, in play or out (in play: not in combat, and not within a few seconds of the last change). Empty style or colour is the default. It waits for the answer:
// the hair it has now, or the refusal and why. Sending it again after a lost answer is safe.
func (c *Client) ChangeHair(ctx context.Context, character, style, colour string) (*pb.HairChanged, error) {
	c.mu.Lock()
	c.hairDone, c.errs = nil, nil
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ChangeHair{ChangeHair: &pb.ChangeHair{Character: character, HairStyle: style, HairColour: colour}}}); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, "the change of hair", false, func() bool { return c.hairDone != nil || len(c.errs) > 0 }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hairDone == nil {
		return nil, fmt.Errorf("hair change refused: %s", hairRefusal(c.errs[0]))
	}
	return c.hairDone, nil
}

// hairRefusals say what the reasons of a refused change_hair mean.
var hairRefusals = map[string]string{
	"not_permitted":  "only the owner may change a character's hair: a credential that was issued for a character, and did not create it, may play it but not change its hair",
	"unknown_style":  "this server does not offer that hair style; the welcome's hair_styles list the ones it does",
	"unknown_colour": "this server does not offer that hair colour; the welcome's hair_colours list the ones it does",
	"in_combat":      "not while fighting: try again when the fight is over",
	"dead":           "a dead character cannot change its hair",
	"too_soon":       "the hair was changed a moment ago; a character may change it once every few seconds, so wait a little and try again",
	"in_play":        "the character is in play; its hair can be changed only when it is not",
	"try_again":      "the character was saved at that moment; try again",
}

func hairRefusal(e *pb.Error) string {
	if why, ok := hairRefusals[e.GetMessage()]; ok {
		return fmt.Sprintf("%s: %s", e.GetMessage(), why)
	}
	return fmt.Sprintf("%v", e)
}

// ChangeFace changes the face and skin tone of one of the account's own characters, by
// ChangeHair's rules (in play: not in combat, and not within a few seconds of the last change of
// hair, face or skin tone). Empty is the default of either. It waits for the answer: the look it has
// now, or the refusal and why. Sending it again after a lost answer is safe.
// It keeps the beard the character has; ChangeFaceWith sends one.
func (c *Client) ChangeFace(ctx context.Context, character, face, skin string) (*pb.FaceChanged, error) {
	return c.ChangeFaceWith(ctx, &pb.ChangeFace{Character: character, Face: face, SkinTone: skin})
}

// ChangeFaceWith is ChangeFace of a whole change_face, the beard set or left out.
func (c *Client) ChangeFaceWith(ctx context.Context, m *pb.ChangeFace) (*pb.FaceChanged, error) {
	c.mu.Lock()
	c.faceDone, c.errs = nil, nil
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ChangeFace{ChangeFace: m}}); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, "the change of face", false, func() bool { return c.faceDone != nil || len(c.errs) > 0 }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.faceDone == nil {
		return nil, fmt.Errorf("face change refused: %s", faceRefusal(c.errs[0]))
	}
	return c.faceDone, nil
}

// faceRefusals say what the reasons of a refused change_face mean.
var faceRefusals = map[string]string{
	"not_permitted":     "only the owner may change a character's face: a credential that was issued for a character, and did not create it, may play it but not change its face",
	"unknown_face":      "this server does not offer that face; the welcome's faces list the ones it does",
	"unknown_skin_tone": "this server does not offer that skin tone; the welcome's skin_tones list the ones it does",
	"unknown_beard":     "this server does not offer that beard; the welcome's beards list the ones it does",
	"in_combat":         "not while fighting: try again when the fight is over",
	"dead":              "a dead character cannot change its face",
	"too_soon":          "the hair, face or skin tone was changed a moment ago; a character may change its looks once every few seconds, so wait a little and try again",
	"in_play":           "the character is in play; only the one you are playing can be changed",
	"try_again":         "the character was saved at that moment; try again",
}

func faceRefusal(e *pb.Error) string {
	if why, ok := faceRefusals[e.GetMessage()]; ok {
		return fmt.Sprintf("%s: %s", e.GetMessage(), why)
	}
	return fmt.Sprintf("%v", e)
}

func bodyRefusal(e *pb.Error) string {
	if why, ok := bodyRefusals[e.GetMessage()]; ok {
		return fmt.Sprintf("%s: %s", e.GetMessage(), why)
	}
	return fmt.Sprintf("%v", e)
}

// ListCharacters asks for the account's characters, the one played
// most recently first, and waits for the answer. It works before select, and
// after it.
func (c *Client) ListCharacters(ctx context.Context) (*pb.CharacterList, error) {
	c.mu.Lock()
	c.list, c.errs = nil, nil
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ListCharacters{ListCharacters: &pb.ListCharacters{}}}); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, "the character list", false, func() bool { return c.list != nil || len(c.errs) > 0 }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.list == nil {
		return nil, fmt.Errorf("list refused: %v", c.errs[0])
	}
	return c.list, nil
}

// ServerSession is the play-session id the server made when select named none,
// or "" if the client chose its own.
func (c *Client) ServerSession() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.started
}

// Sessions lists the account's own most recent sessions, from the server's
// session log; limit 0 is the server's default. The server answers only
// for the account of the credential.
func (c *Client) Sessions(ctx context.Context, limit int) (*pb.SessionsReply, error) {
	return c.askSessions(ctx, &pb.SessionsRequest{Limit: uint32(max(limit, 0))})
}

// SessionLog fetches the server's log of one of the account's own sessions: the
// most recent limit lines (0 is the server's default). A session that is not
// the account's is answered as an unknown one (Refused "unknown_session").
func (c *Client) SessionLog(ctx context.Context, session string, limit int) (*pb.SessionsReply, error) {
	return c.askSessions(ctx, &pb.SessionsRequest{Session: session, Limit: uint32(max(limit, 0))})
}

func (c *Client) askSessions(ctx context.Context, req *pb.SessionsRequest) (*pb.SessionsReply, error) {
	c.mu.Lock()
	c.sessionsReply = nil
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Sessions{Sessions: req}}); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, "the sessions", false, func() bool { return c.sessionsReply != nil }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessionsReply, nil
}

// Select chooses the character and waits for its snapshot.
//
// A select the login queue holds ends with a *QueuedError when ctx does;
// selecting the same character again waits on in the same place, without asking
// again, and returns the snapshot if it came in the meantime.
func (c *Client) Select(ctx context.Context, character, session string) (*pb.Snapshot, error) {
	c.mu.Lock()
	again := c.queuedFor == character && character != ""
	c.queuedFor = ""
	if !again {
		c.snapshot, c.errs = nil, nil
	}
	c.mu.Unlock()
	if !again {
		if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Select{Select: &pb.Select{Character: character, Session: session}}}); err != nil {
			return nil, err
		}
	}
	if err := c.wait(ctx, "snapshot", false, func() bool { return c.snapshot != nil || len(c.errs) > 0 }); err != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		if line := c.soc.queue; line != "" && ctx.Err() != nil {
			c.queuedFor = character
			return nil, &QueuedError{Line: line, Place: QueuePlace(line)}
		}
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.snapshot == nil {
		return nil, fmt.Errorf("select refused: %v", c.errs[0])
	}
	return c.snapshot, nil
}

// Resume asks for the events after lastSeq on the session, and the chat after
// the last numbered line received. The caller sees
// whether a replay (events, no snapshot) or a fresh snapshot came back.
func (c *Client) Resume(ctx context.Context, session string, lastSeq uint64) error {
	c.mu.Lock()
	c.snapshot = nil
	c.mu.Unlock()
	c.mu.Lock()
	lastChat := c.soc.lastChat
	c.mu.Unlock()
	return c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Resume{Resume: &pb.Resume{Session: session, LastSeq: lastSeq, LastChatSeq: &lastChat}}})
}

// Logout leaves the world; the server ends the connection when the
// logout is journaled.
func (c *Client) Logout(ctx context.Context) error {
	return c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Logout{Logout: &pb.Logout{}}})
}

// Ping sends a ping and waits for its pong.
func (c *Client) Ping(ctx context.Context, nonce uint64) error {
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Ping{Ping: &pb.Ping{Nonce: nonce}}}); err != nil {
		return err
	}
	return c.wait(ctx, "the pong", false, func() bool {
		for _, n := range c.pongs {
			if n == nonce {
				return true
			}
		}
		return false
	})
}

// SentIntents lists the ids of the intents sent that are kept, a resend
// included; SentSince reads from a position.
func (c *Client) SentIntents() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.sent...)
}

// Faults lists the departures from exactly-once the client saw in the event
// numbers: an event repeated or skipped.
func (c *Client) Faults() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.faults...)
}

// WaitSpace waits for a snapshot of a space other than from: the connection
// followed the character through a door.
func (c *Client) WaitSpace(ctx context.Context, from string) (*pb.Snapshot, error) {
	if err := c.wait(ctx, "a snapshot of the new space", false, func() bool {
		return c.snapshot != nil && c.snapshot.GetSpace() != from
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot, nil
}

// Intent is a body for Send.
type Intent func(*pb.Intent)

// For makes the intent (or plan) one for another character of the same account
// that is online in the same space (directed play); the server refuses it
// for any other account's character.
func For(character string, body Intent) Intent {
	return func(m *pb.Intent) {
		body(m)
		m.Character = character
	}
}

// MoveTo walks to a point (millimetres).
func MoveTo(x, y int64) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Move{Move: &pb.Move{Destination: &pb.Pos{X: x, Y: y}}} }
}

// Target targets an entity ("" clears).
func Target(id string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Target{Target: &pb.SetTarget{Target: id}} }
}

// Attack turns auto-attack on or off.
func Attack(on bool) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Attack{Attack: &pb.Attack{On: on}} }
}

// Afk flags the character AFK at once, in or out of combat: the /afk command. Any other action of
// the character clears it; so does nothing else. A character that does nothing for 5 minutes out of combat
// is flagged without it, and mobs do not start fights with a flagged one.
func Afk() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Afk{Afk: &pb.Afk{}} }
}

// AutoRetaliate turns the auto-retaliate setting on or off: on, a
// character that is attacked starts attacking the attacker. It is on by default.
func AutoRetaliate(on bool) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_AutoRetaliate{AutoRetaliate: &pb.AutoRetaliate{On: on}} }
}

// Walk keeps the character walking along a heading, in whole degrees (0 east,
// 90 north, counter-clockwise), until Stop. Send it again while the key is held:
// the server ends the walk by itself if none comes within its walk timeout.
func Walk(headingDeg uint32) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Walk{Walk: &pb.Walk{HeadingDeg: headingDeg}} }
}

// Face turns the character to a heading, in whole degrees (0 east, 90 north,
// counter-clockwise), without moving it.
func Face(headingDeg uint32) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Face{Face: &pb.Face{HeadingDeg: headingDeg}} }
}

// Compass maps the eight compass names to headings for Walk.
var Compass = map[string]uint32{"e": 0, "ne": 45, "n": 90, "nw": 135, "w": 180, "sw": 225, "s": 270, "se": 315}

// Stop stops the character where it stands.
func Stop() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Stop{Stop: &pb.Stop{}} }
}

// UseDoor crosses a zone line or enters or leaves an instance.
func UseDoor(door string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_UseDoor{UseDoor: &pb.UseDoor{Door: door}} }
}

// Release gives up a dead character's body: it respawns after the zone's delay.
func Release() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Release{Release: &pb.Release{}} }
}

// InstanceOpen opens an instance of the zone the character is in, from one of
// the presets the zone map lists. It is entered with UseDoor on the
// zone's instance entrance, and left the same way.
func InstanceOpen(preset string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_InstanceOpen{InstanceOpen: &pb.InstanceOpen{Preset: preset}} }
}

// InstanceDryRun asks what opening the preset (or joining another group's
// instance) would replace, opening nothing: the instance_current event answers.
func InstanceDryRun(preset string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_InstanceOpen{InstanceOpen: &pb.InstanceOpen{Preset: preset, DryRun: true}}
	}
}

// InstanceLeave gives up the character's place in its instance.
func InstanceLeave() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_InstanceLeave{InstanceLeave: &pb.InstanceLeave{}} }
}

// InstanceClose ends the character's instance for everyone after a countdown;
// only the group's leader may.
func InstanceClose() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_InstanceClose{InstanceClose: &pb.InstanceClose{}} }
}

// UseAbility uses the ability in a slot (1 to 8) on a target; an empty target
// means the current target, or the character itself for a self ability.
func UseAbility(slot int, target string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_UseAbility{UseAbility: &pb.UseAbility{Slot: uint32(slot), Target: target}}
	}
}

// SetSlot puts a known ability in a slot (1 to 8), out of combat; an empty
// ability clears the slot.
func SetSlot(slot int, ability string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_SetSlot{SetSlot: &pb.SetAbilitySlot{Slot: uint32(slot), Ability: ability}}
	}
}

// The economy's intents. Items are named as the inventory lists
// them ("worn-cap", or "worn-cap!" once traded).

// Equip puts an item from the inventory into a gear slot (head, chest, legs,
// hands, feet, ring1, ring2, neck, main_hand, off_hand); an empty gear picks
// the slot the item names.
func Equip(item, gear string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Equip{Equip: &pb.Equip{Item: item, Gear: gear}} }
}

// Unequip takes the item in a gear slot off.
func Unequip(gear string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Unequip{Unequip: &pb.Unequip{Gear: gear}} }
}

// Buy buys count (0 means 1) of an item from a vendor.
func Buy(npc, item string, count int) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Buy{Buy: &pb.Buy{Npc: npc, Item: item, Count: uint32(count)}} }
}

// Sell sells one item to a vendor.
func Sell(npc, item string) Intent { return SellN(npc, item, 1) }

// SellN sells count copies of an item (a stack sells as many as it holds).
func SellN(npc, item string, count int) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_Sell{Sell: &pb.Sell{Npc: npc, Item: item, Count: uint32(count)}}
	}
}

// SellJunk sells every stackable item with no use in a held contract to a vendor.
func SellJunk(npc string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_SellJunk{SellJunk: &pb.SellJunk{Npc: npc}} }
}

// Discard throws away count (default 1) of a worthless Common item from the bags:
// one the server marks discardable (ItemInfo.discardable).
func Discard(item string, count int) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_Discard{Discard: &pb.Discard{Item: item, Count: uint32(max(count, 0))}}
	}
}

// UseItem uses a consumable from the bags.
func UseItem(item string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_UseItem{UseItem: &pb.UseItem{Item: item}} }
}

// BankExpand buys the next tier of bank slots a banker sells; tier,
// from 1, is the one you mean (0: the next).
func BankExpand(npc string, tier int) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_BankExpand{BankExpand: &pb.BankExpand{Npc: npc, Tier: uint32(tier)}}
	}
}

// Travel buys passage on a route of a ferry NPC.
func Travel(npc, route string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Travel{Travel: &pb.Travel{Npc: npc, Route: route}} }
}

// Train buys an ability from a trainer.
func Train(npc, ability string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Train{Train: &pb.Train{Npc: npc, Ability: ability}} }
}

// Bind sets the bind point to a binder's, for a fee.
func Bind(npc string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Bind{Bind: &pb.BindPoint{Npc: npc}} }
}

// BankDeposit puts an item in the bank at a banker.
func BankDeposit(npc, item string) Intent { return BankDepositN(npc, item, 0) }

// BankDepositN puts count copies of an item in the bank (0 means 1).
func BankDepositN(npc, item string, count int) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_BankDeposit{BankDeposit: &pb.BankItem{Npc: npc, Item: item, Count: uint32(count)}}
	}
}

// BankWithdraw takes an item out of the bank.
func BankWithdraw(npc, item string) Intent { return BankWithdrawN(npc, item, 0) }

// BankWithdrawN takes count copies of an item out of the bank (0 means 1).
func BankWithdrawN(npc, item string, count int) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_BankWithdraw{BankWithdraw: &pb.BankItem{Npc: npc, Item: item, Count: uint32(count)}}
	}
}

// TradeOpen asks another character for a trade window, or agrees to its ask.
func TradeOpen(with string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_TradeOpen{TradeOpen: &pb.TradeOpen{With: with}} }
}

// TradeAddItem puts an item in the offer.
func TradeAddItem(item string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_TradeAdd{TradeAdd: &pb.TradeAdd{Item: item}} }
}

// TradeSetCrowns sets the crowns in the offer.
func TradeSetCrowns(crowns int) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_TradeAdd{TradeAdd: &pb.TradeAdd{Crowns: int64(crowns)}} }
}

// TradeRemoveItem takes an item back out of the offer; an empty item takes the
// offered crowns back.
func TradeRemoveItem(item string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_TradeRemove{TradeRemove: &pb.TradeRemove{Item: item}} }
}

// TradeConfirm confirms the offers as they stand.
func TradeConfirm() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_TradeConfirm{TradeConfirm: &pb.TradeConfirm{}} }
}

// TradeCancel closes the trade window.
func TradeCancel() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_TradeCancel{TradeCancel: &pb.TradeCancel{}} }
}

// Talk talks to an NPC; the answer is a dialogue event.
func Talk(npc string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Talk{Talk: &pb.Talk{Npc: npc}} }
}

// Directions asks an NPC that gives directions: with no entry for its
// list, answered by a directions event; with an entry id of that list, to set
// the destination to it.
func Directions(npc, entry string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Directions{Directions: &pb.Directions{Npc: npc, Entry: entry}} }
}

// RekindlePreview asks the NPC that offers the Rekindling what one would do:
// step 1 of 2, answered by a rekindle event of kind "preview" that
// carries the token step 2 needs.
func RekindlePreview(npc string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_RekindlePreview{RekindlePreview: &pb.RekindlePreview{Npc: npc}}
	}
}

// RekindleConfirm makes the Rekindling in the class, with the preview's token:
// step 2 of 2. vows are the vows taken for the new run, zero or
// more of the preview's.
func RekindleConfirm(npc, class, token string, vows ...string) Intent {
	return RekindleConfirmEcho(npc, class, token, "", vows...)
}

// RekindleConfirmEcho is RekindleConfirm that also takes an Echo for the new
// runs: echo is "class:ability", one of the preview's echoes
// the class may carry; "" keeps the character's own.
func RekindleConfirmEcho(npc, class, token, echo string, vows ...string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_RekindleConfirm{RekindleConfirm: &pb.RekindleConfirm{Npc: npc, ClassId: class, Token: token, Vows: vows, Echo: echo}}
	}
}

// EchoPreview asks the NPC that offers the Rekindling to show the Echo
// ("class:ability", one of the record's echo_offer) a confirm would choose:
// step 1 of 2, answered by a rekindle event of kind
// "echo_preview" that carries the token step 2 needs.
func EchoPreview(npc, echo string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_EchoPreview{EchoPreview: &pb.EchoPreview{Npc: npc, Echo: echo}}
	}
}

// EchoConfirm takes the Echo previewed, with the preview's token:
// step 2 of 2. It changes only at the next Rekindling.
func EchoConfirm(npc, echo, token string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_EchoConfirm{EchoConfirm: &pb.EchoConfirm{Npc: npc, Echo: echo, Token: token}}
	}
}

// OnAssignment declares the character on a client-side assignment, or no longer
// on one: while an agent drives it and its player is not connected,
// the server labels it away on an assignment, in whois and the tell auto-reply.
func OnAssignment(on bool) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_OnAssignment{OnAssignment: &pb.OnAssignment{On: on}} }
}

// ShowHeadgear sets the character's show_headgear setting, on by
// default: off, every viewer draws it without its head slot's look, while the
// item stays worn with its stats. Answered by a show_headgear_changed event.
func ShowHeadgear(on bool) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_ShowHeadgear{ShowHeadgear: &pb.ShowHeadgear{On: on}} }
}

// RekindlePublic sets the character's public_rekindling: off keeps it
// off the Roll of the Hearth and out of the world's news lines. Answered by a
// rekindle event of kind "public_rekindling".
func RekindlePublic(on bool) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_RekindlePublic{RekindlePublic: &pb.RekindlePublic{On: on}} }
}

// BoonPreview asks the NPC that offers the Rekindling what an ember would buy:
// one rank of the boon. Step 1 of 2, answered by a rekindle event of
// kind "boon_preview" that carries the token step 2 needs.
func BoonPreview(npc, boon string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_BoonPreview{BoonPreview: &pb.BoonPreview{Npc: npc, BoonId: boon}}
	}
}

// BoonConfirm spends the ember on the boon previewed, with the preview's token:
// step 2 of 2. A spent ember is final.
func BoonConfirm(npc, boon, token string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_BoonConfirm{BoonConfirm: &pb.BoonConfirm{Npc: npc, BoonId: boon, Token: token}}
	}
}

// SetDestination makes a spot of the zone the character is in its destination.
func SetDestination(x, y int64) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_SetDestination{SetDestination: &pb.SetDestination{Pos: &pb.Pos{X: x, Y: y}}}
	}
}

// ClearDestination clears the character's destination.
func ClearDestination() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_ClearDestination{ClearDestination: &pb.ClearDestination{}} }
}

// ContractAccept takes a contract a board offers.
func ContractAccept(npc, contract string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_ContractAccept{ContractAccept: &pb.ContractAccept{Npc: npc, Contract: contract}}
	}
}

// ContractAbandon gives a contract up.
func ContractAbandon(contract string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_ContractAbandon{ContractAbandon: &pb.ContractAbandon{Contract: contract}}
	}
}

// ContractTurnIn hands a finished contract in at a board.
func ContractTurnIn(npc, contract string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_ContractTurnIn{ContractTurnIn: &pb.ContractTurnIn{Npc: npc, Contract: contract}}
	}
}

// QuestDismiss gives a quest chain up for good: it is never offered to
// this character again. quest is the chain's id; empty means the chain the
// character is on.
func QuestDismiss(quest string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_QuestDismiss{QuestDismiss: &pb.QuestDismiss{Quest: quest}} }
}

// The house companion. CompanionSummon calls it,
// CompanionDismiss sends it away for good, CompanionStance sets what it does by
// itself ("follow", "assist", "guard", "heal" or "passive": the CompanionStances
// below), and CompanionRole chooses its role ("tank", "healer", "melee" or
// "caster") at the Watch Captain. A direct order overrides the stance.

// The stances, roles and orders the server knows.
var (
	CompanionStances = []string{"follow", "assist", "guard", "heal", "passive"}
	CompanionRoles   = []string{"tank", "healer", "melee", "caster"}
	CompanionOrders  = []string{"attack", "move", "stop", "ability", "clear"}
)

func CompanionSummon() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_CompanionSummon{CompanionSummon: &pb.CompanionSummon{}} }
}

func CompanionDismiss() Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_CompanionDismiss{CompanionDismiss: &pb.CompanionDismiss{}} }
}

func CompanionStance(stance string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_CompanionStance{CompanionStance: &pb.CompanionStance{Stance: stance}}
	}
}

func CompanionRole(npc, role string) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_CompanionRole{CompanionRole: &pb.CompanionRole{Npc: npc, Role: role}}
	}
}

// CompanionAttack orders the companion to attack a mob; CompanionMove to walk
// to a point and stand there; CompanionStop to stand and fight nothing until
// told; CompanionUseAbility to use the ability in a slot of its kit once;
// CompanionClear to drop the standing order and go back to the stance.
func CompanionAttack(target string) Intent { return CompanionOrder("attack", target, nil, 0) }
func CompanionMove(x, y int64) Intent {
	return CompanionOrder("move", "", &pb.Pos{X: x, Y: y}, 0)
}
func CompanionStop() Intent  { return CompanionOrder("stop", "", nil, 0) }
func CompanionClear() Intent { return CompanionOrder("clear", "", nil, 0) }
func CompanionUseAbility(slot int, target string) Intent {
	return CompanionOrder("ability", target, nil, slot)
}

// CompanionOrder is the general form of the orders above.
func CompanionOrder(order, target string, dest *pb.Pos, slot int) Intent {
	return func(m *pb.Intent) {
		m.Body = &pb.Intent_CompanionOrder{CompanionOrder: &pb.CompanionOrder{Order: order, Target: target, Destination: dest, Slot: uint32(slot)}}
	}
}

// Step is one step of a plan: an ordinary intent.
type Step func(*pb.PlanStep)

// StepMove, StepStop, StepTarget, StepAttack, StepLoot, StepUseDoor and
// StepRelease are the steps a plan may hold; each is the plan form of the
// intent of the same name.
func StepMove(x, y int64) Step {
	return func(m *pb.PlanStep) { m.Body = &pb.PlanStep_Move{Move: &pb.Move{Destination: &pb.Pos{X: x, Y: y}}} }
}
func StepStop() Step { return func(m *pb.PlanStep) { m.Body = &pb.PlanStep_Stop{Stop: &pb.Stop{}} } }
func StepTarget(id string) Step {
	return func(m *pb.PlanStep) { m.Body = &pb.PlanStep_Target{Target: &pb.SetTarget{Target: id}} }
}
func StepAttack(on bool) Step {
	return func(m *pb.PlanStep) { m.Body = &pb.PlanStep_Attack{Attack: &pb.Attack{On: on}} }
}
func StepLoot(drop string) Step {
	return func(m *pb.PlanStep) { m.Body = &pb.PlanStep_Loot{Loot: &pb.Loot{Drop: drop}} }
}
func StepUseDoor(door string) Step {
	return func(m *pb.PlanStep) { m.Body = &pb.PlanStep_UseDoor{UseDoor: &pb.UseDoor{Door: door}} }
}

// StepUseAbility is the plan form of UseAbility. A plan holds at most one
// movement and one ability or auto-attack toggle.
func StepUseAbility(slot int, target string) Step {
	return func(m *pb.PlanStep) {
		m.Body = &pb.PlanStep_UseAbility{UseAbility: &pb.UseAbility{Slot: uint32(slot), Target: target}}
	}
}

// StepSetSlot puts a known ability in a slot (an empty ability clears it) when
// the round opens, before the plan's other steps: in a turn-based instance
// slots are changed between rounds, as a step of the plan.
func StepSetSlot(slot int, ability string) Step {
	return func(m *pb.PlanStep) {
		m.Body = &pb.PlanStep_SetSlot{SetSlot: &pb.SetAbilitySlot{Slot: uint32(slot), Ability: ability}}
	}
}

// StepCompanionOrder and StepCompanionStance are the plan forms of the
// companion's order and stance. In a turn-based instance the companion does only
// what its owner's plan says; with no such step it keeps to its safe
// default: it stands, and keeps fighting what it fights.
func StepCompanionOrder(order, target string, dest *pb.Pos, slot int) Step {
	return func(m *pb.PlanStep) {
		m.Body = &pb.PlanStep_CompanionOrder{CompanionOrder: &pb.CompanionOrder{Order: order, Target: target, Destination: dest, Slot: uint32(slot)}}
	}
}

func StepCompanionStance(stance string) Step {
	return func(m *pb.PlanStep) {
		m.Body = &pb.PlanStep_CompanionStance{CompanionStance: &pb.CompanionStance{Stance: stance}}
	}
}

func StepRelease() Step {
	return func(m *pb.PlanStep) { m.Body = &pb.PlanStep_Release{Release: &pb.Release{}} }
}

func turnSubmit(standIn bool, steps []Step) Intent {
	return func(m *pb.Intent) {
		ts := &pb.TurnSubmit{StandIn: standIn}
		for _, st := range steps {
			ps := &pb.PlanStep{}
			st(ps)
			ts.Steps = append(ts.Steps, ps)
		}
		m.Body = &pb.Intent_TurnSubmit{TurnSubmit: ts}
	}
}

// TurnSubmit is the character's plan for the next round of a turn-based
// instance: its steps are applied at the round's opening tick, in order.
// A later plan replaces it until the round seals. The intent's result is the
// plan's durable receipt: accepted means the plan counts.
func TurnSubmit(steps ...Step) Intent { return turnSubmit(false, steps) }

// StandIn is a plan the player's own agent submits in the player's place:
// it is used only if the player has no plan of their own when the deadline
// fires. Only an agent credential may submit one.
func StandIn(steps ...Step) Intent { return turnSubmit(true, steps) }

// LootAll takes every drop of yours within reach.
func LootAll() Intent { return Loot("") }

// Loot takes a drop.
func Loot(drop string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Loot{Loot: &pb.Loot{Drop: drop}} }
}

// Sent is an intent as sent: what a client resends, unchanged, if it is unsure
// it arrived.
type Sent struct {
	ID   string
	Seq  uint64
	Body Intent
}

// Send sends a new intent with the next id and sequence number.
func (c *Client) Send(ctx context.Context, prefix string, body Intent) (Sent, error) {
	c.mu.Lock()
	c.seq++
	c.idn++
	s := Sent{ID: fmt.Sprintf("%s-%d", prefix, c.idn), Seq: c.seq, Body: body}
	c.mu.Unlock()
	return s, c.Resend(ctx, s)
}

// Resend sends the intent again under its own id and sequence number. The
// intent's body is called, and the intent counted as sent, with the write lock
// held, so a message written after anything could have seen the body's mark (a
// ping from another goroutine, say) follows the intent on the wire: what the
// body marks as pending is written by the time a later write is made.
func (c *Client) Resend(ctx context.Context, s Sent) error {
	c.mu.Lock()
	delete(c.results, s.ID)
	c.mu.Unlock()
	m := &pb.Intent{IntentId: s.ID, Seq: s.Seq}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	s.Body(m)
	err := c.write(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Intent{Intent: m}})
	c.mu.Lock()
	c.addSent(s.ID)
	c.mu.Unlock()
	return err
}

// Result waits for the intent_result of the id: the answer comes only after
// the tick holding the intent is sealed.
func (c *Client) Result(ctx context.Context, id string) (*pb.IntentResult, error) {
	if err := c.wait(ctx, "the result of "+id, false, func() bool { return c.results[id] != nil || c.unselected }); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.results[id] == nil { // the session has no character: no answer comes
		return nil, ErrNotSelected
	}
	return c.results[id], nil
}

// ErrNotSelected is an intent's answer when the server says the session has no
// character in play (not_selected): none will come until it is selected again.
var ErrNotSelected = errors.New("agentkit: the server says no character is selected on this connection (not_selected)")

// Unselected says whether the server said, since the last snapshot, that the
// session has no character in play.
func (c *Client) Unselected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.unselected
}

// ResultOf is the server's answer to the intent, nil if none has come.
func (c *Client) ResultOf(id string) *pb.IntentResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.results[id]
}

// Do sends an intent and waits for its result.
func (c *Client) Do(ctx context.Context, prefix string, body Intent) (*pb.IntentResult, error) {
	s, err := c.Send(ctx, prefix, body)
	if err != nil {
		return nil, err
	}
	return c.Result(ctx, s.ID)
}

// Until waits for a condition on the replica (the client's own view, built from
// the snapshot and the events).
func (c *Client) Until(ctx context.Context, what string, pred func(*Replica) bool) error {
	return c.wait(ctx, what, false, func() bool { return c.replica != nil && pred(c.replica) })
}

// WaitEvent waits for an event for which pred holds, and returns it.
func (c *Client) WaitEvent(ctx context.Context, what string, pred func(*pb.Event) bool) (*pb.Event, error) {
	var found *pb.Event
	err := c.wait(ctx, what, false, func() bool {
		for _, e := range c.events {
			if pred(e) {
				found = e
				return true
			}
		}
		return false
	})
	return found, err
}

// WaitEventAfter waits for an event numbered after the given one for which
// pred holds, and returns it. After 0 looks at every event seen.
//
// Event numbers begin again in every space the character enters, so the
// number is read in the visit it belongs to: the latest visit to
// have reached it, from where the number falls, and every visit after that.
// An event of an earlier visit is never taken, whatever its number. A caller
// that can should hold a Cursor instead (WaitEventSince), which has no such
// reading to make.
func (c *Client) WaitEventAfter(ctx context.Context, what string, after uint64, pred func(*pb.Event) bool) (*pb.Event, error) {
	e, _, err := c.WaitEventSince(ctx, what, c.CursorAfter(after), pred)
	return e, err
}

// WaitOr waits like WaitEventAfter (an event numbered after the given one for
// which match holds) or Until (cond holds on the replica; cond may be nil), and
// is also woken by an event numbered after the given one for which wake holds
// (a danger alert interrupts any wait). It returns the matching event, or
// the waking one in woke; when cond held, both are nil. Events are taken in
// order, so a match that came before the wake wins. The number is read as
// WaitEventAfter reads it.
func (c *Client) WaitOr(ctx context.Context, what string, after uint64, match func(*pb.Event) bool, cond func(*Replica) bool, wake func(*pb.Event) bool) (found, woke *pb.Event, err error) {
	found, woke, _, err = c.WaitOrSince(ctx, what, c.CursorAfter(after), match, cond, wake)
	return found, woke, err
}

// RecentEvents returns the last n events seen, oldest first.
func (c *Client) RecentEvents(n int) []*pb.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	evs := c.events
	if len(evs) > n {
		evs = evs[len(evs)-n:]
	}
	return append([]*pb.Event(nil), evs...)
}

// RecentEventsWhere returns the last n events for which keep holds, oldest
// first, and how many of the events after the first of them it left out.
func (c *Client) RecentEventsWhere(n int, keep func(*pb.Event) bool) (evs []*pb.Event, skipped int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := len(c.events) - 1; i >= 0 && len(evs) < n; i-- {
		if keep(c.events[i]) {
			evs = append(evs, c.events[i])
		} else {
			skipped++
		}
	}
	slices.Reverse(evs)
	return evs, skipped
}

// View runs f on the replica with the log locked.
func (c *Client) View(f func(*Replica)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.replica != nil {
		f(c.replica)
	}
}

// HasEvent says whether an event for which pred holds has been seen.
func (c *Client) HasEvent(pred func(*pb.Event) bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.ContainsFunc(c.events, pred)
}

// Events returns the distinct events received so far.
func (c *Client) Events() []*pb.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.Event(nil), c.events...)
}

// LastSeq is the number of the last event applied, or of the last snapshot:
// what a resume names.
func (c *Client) LastSeq() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}

// Snapshot is the latest snapshot received.
func (c *Client) Snapshot() *pb.Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

// ZoneMap is the latest zone map received for the space the character is in,
// or nil if it has not arrived yet.
func (c *Client) ZoneMap() *pb.ZoneMap {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.zone
}

// WaitZoneMap waits for the zone map of the given space (any space if empty).
func (c *Client) WaitZoneMap(ctx context.Context, space string) (*pb.ZoneMap, error) {
	if err := c.wait(ctx, "the zone map", false, func() bool {
		return c.zone != nil && (space == "" || c.zone.GetSpace() == space)
	}); err != nil {
		return nil, err
	}
	return c.ZoneMap(), nil
}

// Replica returns a copy of the client's current view.
func (c *Client) Replica() *Replica {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.replica == nil {
		return nil
	}
	out := c.replica.Clone()
	out.ClassResources = c.classRes
	return out
}

// Errors returns the protocol errors received.
func (c *Client) Errors() []*pb.Error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.Error(nil), c.errs...)
}

// Drop kills the connection without a goodbye, as a network failure would.
func (c *Client) Drop() { _ = c.conn.CloseNow() }

// Close ends the connection politely.
func (c *Client) Close() { _ = c.conn.Close(websocket.StatusNormalClosure, "bye") }

// Closed reports whether the connection has ended, and why.
func (c *Client) Closed() (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed, c.closeErr
}

// Ended waits for the server to end the connection and returns the close
// status (-1 if the end was not a close frame).
func (c *Client) Ended(ctx context.Context) (websocket.StatusCode, error) {
	if err := c.wait(ctx, "the connection to end", true, func() bool { return c.closed }); err != nil {
		return -1, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return websocket.CloseStatus(c.closeErr), nil
}

// EndedWithReason is Ended with the reason of the close frame.
func (c *Client) EndedWithReason(ctx context.Context) (websocket.StatusCode, string, error) {
	status, err := c.Ended(ctx)
	if err != nil {
		return -1, "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var ce websocket.CloseError
	if errors.As(c.closeErr, &ce) {
		return status, ce.Reason, nil
	}
	return status, "", nil
}

// Adopt makes c carry on from old after a reconnect: the events already seen,
// the client's view built from them, and its intent numbering. A resume replays
// what was missed into this same log; a fresh snapshot replaces the view.
func (c *Client) Adopt(old *Client) {
	old.mu.Lock()
	defer old.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events, c.evBase, c.handoffs = append([]*pb.Event(nil), old.events...), old.evBase, append([]*pb.Event(nil), old.handoffs...)
	c.visits = append([]visit(nil), old.visits...)
	c.snaps, c.snapsBase = append([]SnapshotAt(nil), old.snaps...), old.snapsBase
	c.deltas, c.deltasBase = append([]DeltaAt(nil), old.deltas...), old.deltasBase
	c.seq, c.idn, c.sent, c.sentBase = old.seq, old.idn, append([]string(nil), old.sent...), old.sentBase
	c.last, c.faults = old.last, append([]string(nil), old.faults...)
	if old.replica != nil {
		c.replica = old.replica.Clone()
	}
	c.soc.chat, c.soc.chatBase = append([]*pb.ChatMessage(nil), old.soc.chat...), old.soc.chatBase
	c.soc.lastChat = old.soc.lastChat
	c.soc.notices, c.soc.noticeBase = append([]*pb.SocialNotice(nil), old.soc.notices...), old.soc.noticeBase
	c.soc.announcements = append([]string(nil), old.soc.announcements...)
	c.soc.news = append([]string(nil), old.soc.news...)
	c.soc.roll, c.soc.rolls = old.soc.roll, old.soc.rolls
	c.zone = old.zone // a resume replays events only: the map stands unless a snapshot replaces it
	for id, r := range old.results {
		c.results[id] = r
	}
}

// ResultsDenied returns the ids of the results received that were refused,
// with their reasons, sorted by id.
func (c *Client) ResultsDenied() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for id, r := range c.results {
		if !r.GetAccepted() {
			out = append(out, id+":"+r.GetReason())
		}
	}
	sort.Strings(out)
	return out
}

// SentIDs returns every intent id sent, and those sent more than once.
func (c *Client) SentIDs() (all, resent []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := map[string]int{}
	for _, id := range c.sent {
		if n[id]++; n[id] == 1 {
			all = append(all, id)
		} else if n[id] == 2 {
			resent = append(resent, id)
		}
	}
	return all, resent
}

// Recent describes the last n events, for an error message.
func (c *Client) Recent(n int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	evs := c.events
	if len(evs) > n {
		evs = evs[len(evs)-n:]
	}
	var parts []string
	for _, e := range evs {
		parts = append(parts, fmt.Sprintf("%d:%s", e.GetSeq(), strings.TrimSpace(prototext.MarshalOptions{}.Format(e))))
	}
	return strings.Join(parts, " | ")
}

// createRefusals say what the reasons of a refused create_character mean.
var createRefusals = map[string]string{
	"name_taken":          "that name is already in use by a character somewhere in the world (names are unique across the world, ignoring case); choose another",
	"bad_name":            "a name is 3 to 16 letters",
	"name_not_allowed":    NameNotAllowed, // a slur or a sexual word
	"unknown_class":       "no such class; the welcome's class menu lists them",
	"too_many_characters": "the account has as many characters as it may have",
	"already_selected":    "this connection already plays a character",
	"unknown_body":        "this server does not offer that body; the welcome's bodies list the ones it does",
	"unknown_style":       "this server does not offer that hair style; the welcome's hair_styles list the ones it does",
	"unknown_colour":      "this server does not offer that hair colour; the welcome's hair_colours list the ones it does",
	"unknown_face":        "this server does not offer that face; the welcome's faces list the ones it does",
	"unknown_skin_tone":   "this server does not offer that skin tone; the welcome's skin_tones list the ones it does",
	"unknown_beard":       "this server does not offer that beard; the welcome's beards list the ones it does",
}

// NameNotAllowed is the signed words of a name refused because it is a slur or a sexual word.
const NameNotAllowed = "That name can't be used here. Please choose another."

// createRefusal is a refused creation as a sentence: the reason code, then what
// it means.
func createRefusal(e *pb.Error) string {
	if why, ok := createRefusals[e.GetMessage()]; ok {
		return fmt.Sprintf("%s: %s", e.GetMessage(), why)
	}
	return fmt.Sprintf("%v", e)
}

// FeatureTickFrames is the hello feature that asks for tick frames and
// self-view deltas (wire.FeatureTickFrames).
const FeatureTickFrames = wire.FeatureTickFrames

// FeatureTakenOver is the hello feature that says the client understands being
// taken over and won't resume by itself after it (wire.FeatureTakenOver).
// Without it the server never lets the connection take a held character.
const FeatureTakenOver = wire.FeatureTakenOver

// Feed returns what arrived after the first ev events, chat lines and notices
// (counts the caller keeps), and a channel that is closed when the log next
// changes. A client that follows the stream (the JavaScript bridge) loops on it:
// take the new entries, then wait on the channel. A resume carries the log over
// (Adopt), so the counts stay good across a reconnect.
func (c *Client) Feed(ev, chat, notice int) (events []*pb.Event, chats []*pb.ChatMessage, notices []*pb.SocialNotice, changed <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	events = append(events, logFrom(c.events, c.evBase, ev)...)
	chats = append(chats, logFrom(c.soc.chat, c.soc.chatBase, chat)...)
	notices = append(notices, logFrom(c.soc.notices, c.soc.noticeBase, notice)...)
	return events, chats, notices, c.changed
}

// snapshotKeep is how many snapshots the client remembers for FeedSnapshots.
const snapshotKeep = 64

// SnapshotAt is a snapshot with its place in the stream: After is how many
// events the client's log held when the snapshot arrived, so it follows the
// first After events and precedes the rest.
type SnapshotAt struct {
	After    int
	Snapshot *pb.Snapshot
}

// FeedSnapshots returns the snapshots taken after the first n (a count the
// caller keeps, which counts the snapshots of the whole connection, a resume
// included) and the new count. A snapshot that fell out of the last
// snapshotKeep is skipped. A snapshot replaces the replica as it arrives, so
// the view is already the new one; this is how a follower of the stream learns
// where in it that happened.
func (c *Client) FeedSnapshots(n int) (snaps []SnapshotAt, total int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	total = c.snapsBase + len(c.snaps)
	return append(snaps, c.snaps[min(max(n-c.snapsBase, 0), len(c.snaps)):]...), total
}

// deltaKeep is how many self-view deltas the client remembers for FeedDeltas.
const deltaKeep = 256

// DeltaAt is a self-view delta with its place in the stream, as SnapshotAt: it
// follows the first After events.
type DeltaAt struct {
	After int
	Delta *pb.SelfDelta
}

// FeedDeltas is FeedSnapshots for the self-view deltas of tick frames: those
// taken after the first n (a count the caller keeps) and the new count. The
// replica already holds what each changed.
func (c *Client) FeedDeltas(n int) (deltas []DeltaAt, total int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	total = c.deltasBase + len(c.deltas)
	return append(deltas, c.deltas[min(max(n-c.deltasBase, 0), len(c.deltas)):]...), total
}

// Unattended is the account's unattended budget today as the server last told it, nil before it has
// (an account that has used none today is told nothing at sign-in).
func (c *Client) Unattended() *pb.UnattendedMeter {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.meter
}
