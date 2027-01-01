// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// ErrLoggedOut is returned by every call after the character logged out.
var ErrLoggedOut = errors.New("agentkit: the character has logged out")

// Config says how an Agent connects.
type Config struct {
	URL        string      // wss://host:port/seq/v1
	TLS        *tls.Config // nil: the system roots
	Credential string      // an agent credential
	Character  string
	// Session names this play session; a resume names it again. Empty: a
	// random one is made.
	Session string
	// Reconnects is how many times a call tries to get the connection back
	// before it gives up (default 3); RetryDelay is the wait between the
	// tries (default 1 s).
	Reconnects int
	RetryDelay time.Duration
	// OnMessage, if set, sees every message the server sends, on every
	// connection the agent makes, reconnects included (see MessageHook). It
	// lets a client record and observe the raw stream while the agent keeps the
	// connection, the reconnects and the resume.
	OnMessage MessageHook
	// Client is the label the agent gives of itself in hello, for the server's
	// session log; "agentkit" if empty. seq-mcp gives "seq-mcp/<version>".
	Client string
	// Features are the optional behaviours hello asks for (wire.Feature...);
	// DefaultFeatures if nil.
	Features []string
	// Sleep waits for d; nil sleeps in real time.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Agent plays one character: a Client with the login done, and a connection
// that is brought back, resumed on the same session, whenever it is lost.
// An intent in flight when the connection is lost is sent again under its own
// id, and the server answers it without applying it twice.
type Agent struct {
	cfg Config

	mu        sync.Mutex
	c         *Client
	loggedOut bool
	selected  bool
	reconns   int
	fresh     int        // reconnects the server answered with a fresh snapshot: the session was gone (a restart)
	closed    bool       // Close was called: nothing brings the connection back
	cuts      []Cut      // cuts taken from a connection and not yet handed out (TakeCuts)
	barred    string     // what the server said when it refused for good (see Barred)
	takenSeen int        // how many of the connection's errors were looked at for it
	taken     *TakenOver // set when the player opened the character elsewhere (see TakenOver)
}

// Connect dials the gateway and presents the credential. No character is
// selected yet (Select); cfg.Character may be empty.
func Connect(ctx context.Context, cfg Config) (*Agent, error) {
	if cfg.Session == "" {
		cfg.Session = NewSessionID()
	}
	if cfg.Client == "" {
		cfg.Client = "agentkit"
	}
	if cfg.Reconnects == 0 {
		cfg.Reconnects = 3
	}
	if cfg.RetryDelay == 0 {
		cfg.RetryDelay = time.Second
	}
	c, err := DialHooked(ctx, cfg.URL, cfg.TLS, cfg.OnMessage)
	if err != nil {
		return nil, err
	}
	if cfg.Features != nil {
		c.SetFeatures(cfg.Features...)
	}
	if _, err := c.HelloAs(ctx, cfg.Credential, cfg.Client); err != nil {
		c.Close()
		return nil, err
	}
	return &Agent{cfg: cfg, c: c}, nil
}

// NewSessionID makes a random play-session id.
func NewSessionID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "agent-" + hex.EncodeToString(b[:])
}

// MySessions lists the account's own most recent sessions from the server's
// session log; limit 0 is the server's default.
func (a *Agent) MySessions(ctx context.Context, limit int) (rep *pb.SessionsReply, err error) {
	err = a.Mended(ctx, func(c *Client) (err error) {
		rep, err = c.Sessions(ctx, limit)
		return err
	})
	return rep, err
}

// SessionLog fetches the server's log of one of the account's own sessions.
func (a *Agent) SessionLog(ctx context.Context, session string, limit int) (rep *pb.SessionsReply, err error) {
	err = a.Mended(ctx, func(c *Client) (err error) {
		rep, err = c.SessionLog(ctx, session, limit)
		return err
	})
	return rep, err
}

// SentIntents lists the ids of the intents sent in this session so far.
func (a *Agent) SentIntents() []string { return a.Client().SentIntents() }

// Welcome is what the server said when the credential was accepted.
func (a *Agent) Welcome() *pb.Welcome { return a.Client().Welcome() }

// Classes is the class menu the server sent with the welcome: each class a
// character can be made of, with its roles, a line about it and the level-1 kit
// every new character of it starts with.
func (a *Agent) Classes() []*pb.ClassInfo { return a.Client().Welcome().GetClasses() }

// Bodies are the bodies the server takes at creation, from the welcome:
// empty from a server that predates them, which takes the one it has. A client
// offers the choice only when more than one is listed.
func (a *Agent) Bodies() []pb.BodyType { return a.Client().Welcome().GetBodies() }

// HairStyles are the hair style ids the server takes, in the welcome's order.
func (a *Agent) HairStyles() []string { return a.Client().Welcome().GetHairStyles() }

// HairColours are the hair colour ids the server takes, in the welcome's order.
func (a *Agent) HairColours() []string { return a.Client().Welcome().GetHairColours() }

// Faces are the face ids the server takes, in the welcome's order.
func (a *Agent) Faces() []string { return a.Client().Welcome().GetFaces() }

// SkinTones are the skin tones the server takes, light to deep, in the welcome's order.
func (a *Agent) SkinTones() []*pb.SkinTone { return a.Client().Welcome().GetSkinTones() }

// Beards are the beard ids the server takes, in the welcome's order: none, then b1 to b6.
func (a *Agent) Beards() []string { return a.Client().Welcome().GetBeards() }

// CreateCharacter makes a character of the account with a name and a class,
// and returns its id, which Select takes. The credential may play
// the characters it created.
func (a *Agent) CreateCharacter(ctx context.Context, name, class string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return "", ErrLoggedOut
	}
	cc, err := a.c.CreateCharacter(ctx, name, class)
	if err != nil {
		return "", err
	}
	return cc.GetCharacter(), nil
}

// CreateCharacterBody is CreateCharacter with a body: "female" or
// "male", or "" for the server's default. It answers with the whole created
// record, the id Select takes and the stored body, so a select that fails can
// be tried again without creating a second character.
func (a *Agent) CreateCharacterBody(ctx context.Context, name, class, body string) (*pb.CharacterCreated, error) {
	b, err := ParseBody(body)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return nil, ErrLoggedOut
	}
	return a.c.CreateCharacterBody(ctx, name, class, b)
}

// CreateCharacterLook is CreateCharacterBody with a hair style and colour: ids of the
// welcome's hair_styles and hair_colours, "" for the default. Any style on either body.
func (a *Agent) CreateCharacterLook(ctx context.Context, name, class, body, hairStyle, hairColour string) (*pb.CharacterCreated, error) {
	b, err := ParseBody(body)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return nil, ErrLoggedOut
	}
	return a.c.CreateCharacterWith(ctx, &pb.CreateCharacter{Name: name, Class: class, BodyType: b,
		HairStyle: normID(hairStyle), HairColour: normID(hairColour)})
}

// CreateCharacterFace is CreateCharacterLook with a face and a skin tone: ids of the
// welcome's faces and skin_tones, "" for the default.
func (a *Agent) CreateCharacterFace(ctx context.Context, name, class, body, hairStyle, hairColour, face, skinTone string) (*pb.CharacterCreated, error) {
	return a.CreateCharacterBeard(ctx, name, class, body, hairStyle, hairColour, face, skinTone, "")
}

// CreateCharacterBeard is CreateCharacterFace with a beard: an id of the welcome's beards,
// "" for the default (the beard the face brings, if any).
func (a *Agent) CreateCharacterBeard(ctx context.Context, name, class, body, hairStyle, hairColour, face, skinTone, beard string) (*pb.CharacterCreated, error) {
	b, err := ParseBody(body)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return nil, ErrLoggedOut
	}
	return a.c.CreateCharacterWith(ctx, &pb.CreateCharacter{Name: name, Class: class, BodyType: b,
		HairStyle: normID(hairStyle), HairColour: normID(hairColour), Face: normID(face), SkinTone: normID(skinTone), Beard: normID(beard)})
}

// ChangeFace is the owner's change of face and skin tone, by ChangeHair's rules: a face and
// a skin tone id ("" for the default of either), free, of a character that is not in play or the one
// this agent plays (then refused in combat and while dead, and once every few seconds with hair). It
// answers with the look the character has now. It keeps the beard the character has:
// ChangeFaceBeard changes that too.
func (a *Agent) ChangeFace(ctx context.Context, character, face, skinTone string) (*pb.FaceChanged, error) {
	return a.changeFace(ctx, &pb.ChangeFace{Character: character, Face: normID(face), SkinTone: normID(skinTone)})
}

// ChangeFaceBeard is ChangeFace with the beard: an id of the welcome's beards, "" for the
// default (the beard the face brings, if any), changed with the face by the same rules.
func (a *Agent) ChangeFaceBeard(ctx context.Context, character, face, skinTone, beard string) (*pb.FaceChanged, error) {
	b := normID(beard)
	return a.changeFace(ctx, &pb.ChangeFace{Character: character, Face: normID(face), SkinTone: normID(skinTone), Beard: &b})
}

func (a *Agent) changeFace(ctx context.Context, m *pb.ChangeFace) (*pb.FaceChanged, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return nil, ErrLoggedOut
	}
	return a.c.ChangeFaceWith(ctx, m)
}

// ChangeHair is the owner's change of hair: a style and a colour id ("" for the default
// of either), of a character that is not in play, free and as often as wanted. Only the owner may
// make it, as for the body. It answers with the hair the character has now.
func (a *Agent) ChangeHair(ctx context.Context, character, style, colour string) (*pb.HairChanged, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return nil, ErrLoggedOut
	}
	return a.c.ChangeHair(ctx, character, normID(style), normID(colour))
}

// normID is an id as a person may type it: "Dark brown" is dark_brown, "M3" is m3.
func normID(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), " ", "_")
}

// ChangeBody is the owner's one free change of body: "female" or "male", of a character that
// is not in play. Only the owner may make it: a credential issued for a character may play it but not
// change its body (one that created it may). It answers with the body the character has now.
func (a *Agent) ChangeBody(ctx context.Context, character, body string) (*pb.BodyChanged, error) {
	b, err := ParseBody(body)
	if err != nil {
		return nil, err
	}
	if b == pb.BodyType_BODY_TYPE_UNSPECIFIED {
		return nil, errors.New("say the body: female or male")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return nil, ErrLoggedOut
	}
	return a.c.ChangeBody(ctx, character, b)
}

// ListCharacters lists the characters of the account that the credential may
// play: id, name, class, level, zone, last played and whether it is
// online, the one played most recently first. It works before Select.
func (a *Agent) ListCharacters(ctx context.Context) ([]*pb.CharacterEntry, error) {
	var l *pb.CharacterList
	err := a.Mended(ctx, func(c *Client) (err error) {
		l, err = c.ListCharacters(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return l.GetCharacters(), nil
}

// Select chooses the character to play and returns its snapshot.
func (a *Agent) Select(ctx context.Context, character string) (*pb.Snapshot, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return nil, ErrLoggedOut
	}
	if a.selected {
		return nil, fmt.Errorf("already playing %s", a.cfg.Character)
	}
	snap, err := a.c.Select(ctx, character, a.cfg.Session)
	if err != nil {
		return nil, err
	}
	a.cfg.Character, a.selected = character, true
	return snap, nil
}

// Login is Connect and Select: it dials the gateway, presents the credential
// and selects cfg.Character. It returns the character's first snapshot.
func Login(ctx context.Context, cfg Config) (*Agent, *pb.Snapshot, error) {
	a, err := Connect(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	snap, err := a.Select(ctx, cfg.Character)
	if err != nil {
		a.Close()
		return nil, nil, err
	}
	return a, snap, nil
}

// Character is the character this agent plays.
func (a *Agent) Character() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.selected {
		return ""
	}
	return a.cfg.Character
}

// Session is the id of this play session.
func (a *Agent) Session() string { return a.cfg.Session }

// Client is the current connection (it changes on a reconnect).
func (a *Agent) Client() *Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.c
}

// Reconnects is how many times the connection was brought back.
func (a *Agent) Reconnects() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.reconns
}

// LoggedOut reports whether the character has logged out.
func (a *Agent) LoggedOut() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loggedOut
}

func (a *Agent) sleep(ctx context.Context, d time.Duration) error {
	if a.cfg.Sleep != nil {
		return a.cfg.Sleep(ctx, d)
	}
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Reconnect drops the current connection, if it is still up, and brings back
// a new one: it presents the credential again and resumes the session after
// the last event seen. If the server cannot replay (the session is unknown) it
// selects the character again and takes a fresh snapshot. The log and the
// replica carry over. Before a character is selected there is nothing to
// resume: the new connection only presents the credential.
func (a *Agent) Reconnect(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loggedOut {
		return ErrLoggedOut
	}
	if a.barred != "" {
		return a.barredError()
	}
	a.harvest(a.c)
	if a.taken != nil {
		return a.taken.err()
	}
	if a.closed {
		return errors.New("the connection was closed")
	}
	old := a.c
	a.harvest(old) // what the server said before it closed, kept before the connection goes
	if a.barred != "" {
		old.Drop()
		return a.barredError()
	}
	old.Drop()
	var last error
	for try := 0; try <= a.cfg.Reconnects; try++ {
		if try > 0 {
			if err := a.sleep(ctx, a.cfg.RetryDelay); err != nil {
				return err
			}
		}
		nc, fresh, err := a.attach(ctx, old)
		if err == nil {
			a.c, a.takenSeen = nc, 0
			a.reconns++
			if fresh {
				a.fresh++
			}
			return nil
		}
		last = err
		var fatal fatalError
		if errors.As(err, &fatal) || ctx.Err() != nil {
			if a.barred != "" {
				return a.barredError()
			}
			break
		}
	}
	return fmt.Errorf("could not get the connection back: %w", last)
}

// fatalError is a refusal that trying again will not change.
type fatalError struct{ err error }

func (f fatalError) Error() string { return f.err.Error() }
func (f fatalError) Unwrap() error { return f.err }

// attach makes the new connection and carries the session over to it. fresh
// says the server no longer had the session and the character was selected
// again, with a fresh snapshot: what happened while the connection was down was
// not replayed. The caller holds a.mu.
func (a *Agent) attach(ctx context.Context, old *Client) (_ *Client, fresh bool, _ error) {
	nc, err := DialHooked(ctx, a.cfg.URL, a.cfg.TLS, a.cfg.OnMessage)
	if err != nil {
		return nil, false, err
	}
	if a.cfg.Features != nil {
		nc.SetFeatures(a.cfg.Features...)
	}
	nc.Adopt(old)
	fail := func(err error) (*Client, bool, error) { a.harvest(nc); nc.Drop(); return nil, false, err }
	if _, err := nc.HelloAs(ctx, a.cfg.Credential, a.cfg.Client); err != nil {
		if a.harvest(nc); a.barred != "" {
			return fail(fatalError{err}) // refused for good: trying again will not change it
		}
		if closed, _ := nc.Closed(); closed {
			return fail(err) // the connection went, not the credential
		}
		return fail(fatalError{err})
	}
	if !a.selected {
		return nc, false, nil // signed in, no character yet: nothing to resume
	}
	if err := nc.Resume(ctx, a.cfg.Session, nc.LastSeq()); err != nil {
		return fail(err)
	}
	// The server handles messages in order: when the pong is back, a replay
	// or a refusal of the resume is back too.
	if err := nc.Ping(ctx, 1); err != nil {
		return fail(err)
	}
	refused := old.Unselected() // a session left with no character (a crossing the server refused): select it again
	for _, e := range nc.Errors() {
		refused = refused || e.GetCode() == pb.ErrorCode_ERROR_CODE_SELECT_REFUSED
	}
	if refused {
		if _, err := nc.Select(ctx, a.cfg.Character, a.cfg.Session); err != nil {
			return fail(fatalError{err})
		}
		return nc, true, nil
	}
	return nc, false, nil
}

// Do sends an intent and waits for its result. If the connection is lost on
// the way it is brought back and the intent is sent again, under the same id.
func (a *Agent) Do(ctx context.Context, prefix string, body Intent) (*pb.IntentResult, error) {
	if a.LoggedOut() {
		return nil, ErrLoggedOut
	}
	s, err := a.Client().Send(ctx, prefix, body)
	for try := 0; ; try++ {
		if err == nil {
			var r *pb.IntentResult
			if r, err = a.Client().Result(ctx, s.ID); err == nil {
				return r, nil
			}
		}
		if ctx.Err() != nil || a.LoggedOut() {
			return nil, err
		}
		// Any failure with the connection up is not ours to mend, but a session
		// left with no character (a crossing the server refused): the character
		// is selected again, and the intent sent again.
		if closed, _ := a.Client().Closed(); !closed && !errors.As(err, new(*SendError)) && !errors.Is(err, ErrNotSelected) {
			return nil, err
		}
		if rerr := a.Reconnect(ctx); rerr != nil {
			return nil, rerr
		}
		err = a.Client().Resend(ctx, s)
	}
}

// Move walks to a point (millimetres).
func (a *Agent) Move(ctx context.Context, x, y int64) (*pb.IntentResult, error) {
	return a.Do(ctx, "move", MoveTo(x, y))
}

// Face turns the character to a heading in degrees without moving it, out of
// combat and while standing (see the Face intent).
func (a *Agent) Face(ctx context.Context, headingDeg uint32) (*pb.IntentResult, error) {
	return a.Do(ctx, "face", Face(headingDeg))
}

// Walk walks along a heading in degrees until Stop (see the Walk intent).
func (a *Agent) Walk(ctx context.Context, headingDeg uint32) (*pb.IntentResult, error) {
	return a.Do(ctx, "walk", Walk(headingDeg))
}

// Stop stops where the character stands.
func (a *Agent) Stop(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "stop", Stop())
}

// Target targets an entity; "" clears the target.
func (a *Agent) Target(ctx context.Context, id string) (*pb.IntentResult, error) {
	return a.Do(ctx, "target", Target(id))
}

// Attack turns auto-attack on or off.
func (a *Agent) Attack(ctx context.Context, on bool) (*pb.IntentResult, error) {
	return a.Do(ctx, "attack", Attack(on))
}

// Afk flags the character AFK at once.
func (a *Agent) Afk(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "afk", Afk())
}

// ShowHeadgear turns the character's show_headgear setting on or off.
func (a *Agent) ShowHeadgear(ctx context.Context, on bool) (*pb.IntentResult, error) {
	return a.Do(ctx, "show_headgear", ShowHeadgear(on))
}

// AutoRetaliate turns the auto-retaliate setting on or off.
func (a *Agent) AutoRetaliate(ctx context.Context, on bool) (*pb.IntentResult, error) {
	return a.Do(ctx, "auto_retaliate", AutoRetaliate(on))
}

// UseAbility uses the ability in a slot (1 to 8) on a target (an entity id;
// empty means the current target, or yourself for a self ability). An
// accepted intent has started the ability: an instant one has taken effect,
// a cast has begun (cast_started; ability_used when it lands, or
// cast_cancelled or cast_interrupted). Moving cancels a cast.
func (a *Agent) UseAbility(ctx context.Context, slot int, target string) (*pb.IntentResult, error) {
	return a.Do(ctx, "ability", UseAbility(slot, target))
}

// SetSlot puts a known ability in a slot (1 to 8), out of combat; an empty
// ability clears the slot. The event slot_set confirms it.
func (a *Agent) SetSlot(ctx context.Context, slot int, ability string) (*pb.IntentResult, error) {
	return a.Do(ctx, "slot", SetSlot(slot, ability))
}

// The economy. Each accepted intent is followed by a reward event
// of its kind ("buy", "sell", "train", "bind", "equip", "bank", "trade", and
// "fee" for a Peril entry fee) once it is saved, and a fresh snapshot, so the
// replica's crowns, inventory, gear and bank are right when WaitEvent returns it.

// Equip puts an item from the inventory into a gear slot ("" picks the slot
// the item names). Only out of combat.
func (a *Agent) Equip(ctx context.Context, item, gear string) (*pb.IntentResult, error) {
	return a.Do(ctx, "equip", Equip(item, gear))
}

// Unequip takes the item in a gear slot off.
func (a *Agent) Unequip(ctx context.Context, gear string) (*pb.IntentResult, error) {
	return a.Do(ctx, "unequip", Unequip(gear))
}

// Buy buys count (0 means 1) of an item a vendor stocks, within 5 m of it.
func (a *Agent) Buy(ctx context.Context, npc, item string, count int) (*pb.IntentResult, error) {
	return a.Do(ctx, "buy", Buy(npc, item, count))
}

// Sell sells one item to a vendor for a share of its price (the sell price the
// item shows; a quarter unless the world's economy says otherwise).
func (a *Agent) Sell(ctx context.Context, npc, item string) (*pb.IntentResult, error) {
	return a.Do(ctx, "sell", Sell(npc, item))
}

// SellN sells count copies of an item (a stack sells as many as it holds).
func (a *Agent) SellN(ctx context.Context, npc, item string, count int) (*pb.IntentResult, error) {
	return a.Do(ctx, "sell", SellN(npc, item, count))
}

// SellJunk sells every junk item you carry to a vendor.
func (a *Agent) SellJunk(ctx context.Context, npc string) (*pb.IntentResult, error) {
	return a.Do(ctx, "selljunk", SellJunk(npc))
}

// Discard throws away count (default 1) of an item in your bags that no vendor
// buys: Common, no sell price, not a quest's. The answer is a reward
// event of kind "discard"; anything else is refused with what to do instead.
func (a *Agent) Discard(ctx context.Context, item string, count int) (*pb.IntentResult, error) {
	return a.Do(ctx, "discard", Discard(item, count))
}

// UseItem uses a consumable from your bags: a heal gives hit points at
// once, a regen a resting bonus for a while; the answer is a reward event of
// kind "use". It is refused on cooldown, at full health (a heal), and in combat
// for an item that forbids it.
func (a *Agent) UseItem(ctx context.Context, item string) (*pb.IntentResult, error) {
	return a.Do(ctx, "use", UseItem(item))
}

// BankExpand buys the next tier of bank slots a banker sells.
func (a *Agent) BankExpand(ctx context.Context, npc string) (*pb.IntentResult, error) {
	return a.Do(ctx, "bankexpand", BankExpand(npc, 0))
}

// Travel buys passage on a route of a ferry.
func (a *Agent) Travel(ctx context.Context, npc, route string) (*pb.IntentResult, error) {
	return a.Do(ctx, "travel", Travel(npc, route))
}

// LootAll takes every drop of yours within reach.
func (a *Agent) LootAll(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "loot", LootAll())
}

// Train buys an ability from a trainer of your class, at the level it unlocks.
func (a *Agent) Train(ctx context.Context, npc, ability string) (*pb.IntentResult, error) {
	return a.Do(ctx, "train", Train(npc, ability))
}

// Bind sets your bind point to a binder's, for a fee.
func (a *Agent) Bind(ctx context.Context, npc string) (*pb.IntentResult, error) {
	return a.Do(ctx, "bind", Bind(npc))
}

// BankDeposit and BankWithdraw move an item between the inventory and the bank
// at a banker.
func (a *Agent) BankDeposit(ctx context.Context, npc, item string) (*pb.IntentResult, error) {
	return a.Do(ctx, "deposit", BankDeposit(npc, item))
}

func (a *Agent) BankWithdraw(ctx context.Context, npc, item string) (*pb.IntentResult, error) {
	return a.Do(ctx, "withdraw", BankWithdraw(npc, item))
}

// BankDepositN and BankWithdrawN move count copies of an item (0 means 1).
func (a *Agent) BankDepositN(ctx context.Context, npc, item string, count int) (*pb.IntentResult, error) {
	return a.Do(ctx, "deposit", BankDepositN(npc, item, count))
}

func (a *Agent) BankWithdrawN(ctx context.Context, npc, item string, count int) (*pb.IntentResult, error) {
	return a.Do(ctx, "withdraw", BankWithdrawN(npc, item, count))
}

// TradeOpen asks another character for a trade window, or agrees to its ask
// (the window is open when both asked). TradeAddItem and TradeSetCrowns fill
// your side, TradeRemoveItem takes an item back, TradeConfirm confirms the
// offers as they stand (a change to either offer clears both confirmations),
// and TradeCancel closes the window. When both confirm the trade applies at
// once, all of it: the items arrive marked as traded once (they cannot be
// traded again), and a reward event of kind "trade" follows.
func (a *Agent) TradeOpen(ctx context.Context, with string) (*pb.IntentResult, error) {
	return a.Do(ctx, "tradeopen", TradeOpen(with))
}

func (a *Agent) TradeAddItem(ctx context.Context, item string) (*pb.IntentResult, error) {
	return a.Do(ctx, "tradeadd", TradeAddItem(item))
}

func (a *Agent) TradeSetCrowns(ctx context.Context, crowns int) (*pb.IntentResult, error) {
	return a.Do(ctx, "tradecrowns", TradeSetCrowns(crowns))
}

func (a *Agent) TradeRemoveItem(ctx context.Context, item string) (*pb.IntentResult, error) {
	return a.Do(ctx, "traderemove", TradeRemoveItem(item))
}

func (a *Agent) TradeConfirm(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "tradeconfirm", TradeConfirm())
}

func (a *Agent) TradeCancel(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "tradecancel", TradeCancel())
}

// Dialogue and contracts. Talk answers with a dialogue event, and a
// fresh snapshot (the board's offers, a vendor's stock); the replica's
// Dialogues holds the last answer of each NPC. A contract board is an NPC whose
// NpcInfo lists the Offers matched to your level (they stay the same until the
// board's window ends, 30 minutes of game time unless the content sets it); ContractAccept takes one (up to three at a time),
// ContractAbandon gives one up anywhere, and ContractTurnIn hands a finished one
// in at its board. Each accepted intent is followed by a reward event of kind
// "contract_accept", "contract_abandon" or "contract_turn_in" once it is saved,
// and a fresh snapshot, whose Contracts says how far each contract has got. A
// kill you took part in, or a marker you reached, moves a contract along with a
// "contract_progress" reward event. A world event is announced to you with a
// world_event event when it starts, loses a mob to its goal, and ends.
func (a *Agent) Talk(ctx context.Context, npc string) (*pb.IntentResult, error) {
	return a.Do(ctx, "talk", Talk(npc))
}

// Directions asks an NPC for its list of directions (entry empty) or chooses an
// entry of it, which sets the destination.
func (a *Agent) Directions(ctx context.Context, npc, entry string) (*pb.IntentResult, error) {
	return a.Do(ctx, "directions", Directions(npc, entry))
}

// RekindlePreview asks the NPC that offers the Rekindling (the binder,
// where the pack has one) what a Rekindling would do: what resets, what stays,
// the classes on offer, and a token valid two minutes. The replica's
// RekindlePreview holds the answer. Refused unless the character is at the
// level cap and has been credited with a kill of a gate mob since its last
// Rekindling, alive, out of combat, in the world (not an instance) and at the
// NPC.
func (a *Agent) RekindlePreview(ctx context.Context, npc string) (*pb.IntentResult, error) {
	return a.Do(ctx, "rekindlepreview", RekindlePreview(npc))
}

// ErrNoRekindlePreview is RekindleConfirm's error when the character has no
// current preview: an agent must preview first.
var ErrNoRekindlePreview = errors.New("agentkit: no current Rekindling preview: call RekindlePreview first, then confirm within two minutes")

// RekindleConfirm makes the Rekindling in the class, one of the
// preview's classes, with the current preview's token: the character starts
// again at level 1, keeping itself, its count and its title. vows are the vows
// it takes for the new run, zero or more of the preview's. Without a
// current preview it sends nothing and returns ErrNoRekindlePreview.
func (a *Agent) RekindleConfirm(ctx context.Context, npc, class string, vows ...string) (*pb.IntentResult, error) {
	return a.RekindleConfirmEcho(ctx, npc, class, "", vows...)
}

// RekindleConfirmEcho is RekindleConfirm that also takes an Echo:
// echo is "class:ability", one of the preview's echoes whose
// for_classes holds class; "" keeps the character's own.
func (a *Agent) RekindleConfirmEcho(ctx context.Context, npc, class, echo string, vows ...string) (*pb.IntentResult, error) {
	var token string
	a.Client().View(func(r *Replica) {
		if p := r.RekindlePreview; p != nil {
			token = p.GetPreview().GetToken()
		}
	})
	if token == "" {
		return nil, ErrNoRekindlePreview
	}
	return a.Do(ctx, "rekindleconfirm", RekindleConfirmEcho(npc, class, token, echo, vows...))
}

// EchoPreview asks the NPC that offers the Rekindling to show the Echo
// ("class:ability", one of the record's echo_offer) a confirm would
// choose, with a token valid two minutes. The replica's EchoPreview holds the
// answer. Refused at the NPC as RekindlePreview is (eligibility aside), and
// with "no_rekindling" (the Echo is off), "echo_chosen", "unknown_echo",
// "echo_not_earned", "echo_own_class", "echo_level", "echo_excluded" or
// "echo_resource".
func (a *Agent) EchoPreview(ctx context.Context, npc, echo string) (*pb.IntentResult, error) {
	return a.Do(ctx, "echopreview", EchoPreview(npc, echo))
}

// ErrNoEchoPreview is EchoConfirm's error when the character has no current
// Echo preview: an agent must preview first.
var ErrNoEchoPreview = errors.New("agentkit: no current Echo preview: call EchoPreview first, then confirm within two minutes")

// EchoConfirm takes the Echo of the current Echo preview, with
// its token: it is then in slot 9, until the next Rekindling. Without a
// current Echo preview it sends nothing and returns ErrNoEchoPreview.
func (a *Agent) EchoConfirm(ctx context.Context, npc string) (*pb.IntentResult, error) {
	var token, echo string
	a.Client().View(func(r *Replica) {
		if p := r.EchoPreview; p != nil {
			token, echo = p.GetEchoPreview().GetToken(), p.GetEchoClass()+":"+p.GetEchoAbility()
		}
	})
	if token == "" {
		return nil, ErrNoEchoPreview
	}
	return a.Do(ctx, "echoconfirm", EchoConfirm(npc, echo, token))
}

// BoonPreview asks the NPC that offers the Rekindling what an ember would buy:
// one rank of the boon, the percent it would add, the embers unspent
// and a token valid two minutes. The replica's BoonPreview holds the answer.
// Refused at the NPC as RekindlePreview is (eligibility aside), and with
// "no_rekindling" (no boons), "unknown_boon", "no_ember", "boon_cap" or
// "boon_maxed".
func (a *Agent) BoonPreview(ctx context.Context, npc, boon string) (*pb.IntentResult, error) {
	return a.Do(ctx, "boonpreview", BoonPreview(npc, boon))
}

// ErrNoBoonPreview is BoonConfirm's error when the character has no current
// boon preview: an agent must preview first.
var ErrNoBoonPreview = errors.New("agentkit: no current boon preview: call BoonPreview first, then confirm within two minutes")

// BoonConfirm spends an ember on the boon of the current boon preview,
// with its token. A spent ember is final. Without a current boon preview it
// sends nothing and returns ErrNoBoonPreview.
func (a *Agent) BoonConfirm(ctx context.Context, npc string) (*pb.IntentResult, error) {
	var token, boon string
	a.Client().View(func(r *Replica) {
		if p := r.BoonPreview; p != nil {
			token, boon = p.GetBoonPreview().GetToken(), p.GetBoon()
		}
	})
	if token == "" {
		return nil, ErrNoBoonPreview
	}
	return a.Do(ctx, "boonconfirm", BoonConfirm(npc, boon, token))
}

// SetPublicRekindling sets the character's public_rekindling, on by
// default: off keeps it off the Roll of the Hearth and out of the world's news
// lines, and on puts it back. Its title still shows by its name either way.
// The replica's Rekindle.Private follows the answer.
func (a *Agent) SetPublicRekindling(ctx context.Context, on bool) (*pb.IntentResult, error) {
	return a.Do(ctx, "rekindlepublic", RekindlePublic(on))
}

// ErrNoRoll is ReadRoll's error when the talk was answered but no Roll came:
// the NPC is not the Roll's board.
var ErrNoRoll = errors.New("agentkit: no Roll came: the NPC is not the board of the Roll of the Hearth")

// ReadRoll reads the Roll of the Hearth at its board: a talk to the
// board's NPC, within reach, answered by the Roll before the talk's result.
// The client's Roll keeps it.
func (a *Agent) ReadRoll(ctx context.Context, board string) (*pb.RollBoard, *pb.IntentResult, error) {
	n := a.Client().rollsReceived()
	res, err := a.Do(ctx, "readroll", Talk(board))
	if err != nil || !res.GetAccepted() {
		return nil, res, err
	}
	if a.Client().rollsReceived() == n {
		return nil, res, ErrNoRoll
	}
	return a.Client().Roll(), res, nil
}

// SetDestination sets the destination to a spot of the zone the character is in.
func (a *Agent) SetDestination(ctx context.Context, x, y int64) (*pb.IntentResult, error) {
	return a.Do(ctx, "setdestination", SetDestination(x, y))
}

// ClearDestination clears the destination.
func (a *Agent) ClearDestination(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "cleardestination", ClearDestination())
}

func (a *Agent) ContractAccept(ctx context.Context, npc, contract string) (*pb.IntentResult, error) {
	return a.Do(ctx, "contractaccept", ContractAccept(npc, contract))
}

func (a *Agent) ContractAbandon(ctx context.Context, contract string) (*pb.IntentResult, error) {
	return a.Do(ctx, "contractabandon", ContractAbandon(contract))
}

func (a *Agent) ContractTurnIn(ctx context.Context, npc, contract string) (*pb.IntentResult, error) {
	return a.Do(ctx, "contractturnin", ContractTurnIn(npc, contract))
}

// Quest chains. A new character is offered a guided first chain: its
// current step, with what it points at and what it pays, is the replica's
// Quest (nil when the character is on none). Each change is a "quest" event
// ("offered", "step", "done", "dismissed") and a fresh snapshot, and a step's
// reward is paid with it. A chain only guides: nothing in the game waits for
// it, so it may be ignored. QuestDismiss gives it up for good (empty quest: the
// chain the character is on); it is never offered to that character again,
// and the character's other characters keep theirs.
func (a *Agent) QuestDismiss(ctx context.Context, quest string) (*pb.IntentResult, error) {
	return a.Do(ctx, "questdismiss", QuestDismiss(quest))
}

// The house companion. The companion quest is the Watch Captain's in
// Thornwick (a chain of contracts at the captain's board); once it is done,
// CompanionRole chooses the recruit's role at the captain (and may change it
// there any time), and CompanionSummon calls it: it then comes by itself
// whenever you join a space, until CompanionDismiss. It takes a party slot and
// is paid nothing. Its state is the replica's Companion; every change is a
// "companion" event and a fresh snapshot. CompanionStance sets what it does by
// itself, and the orders override that: CompanionAttack, CompanionMove,
// CompanionStop, CompanionUseAbility and CompanionClear. It is never independent:
// it goes when you disconnect and is back when you are.
func (a *Agent) CompanionSummon(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionsummon", CompanionSummon())
}

func (a *Agent) CompanionDismiss(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "companiondismiss", CompanionDismiss())
}

func (a *Agent) CompanionStance(ctx context.Context, stance string) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionstance", CompanionStance(stance))
}

func (a *Agent) CompanionRole(ctx context.Context, npc, role string) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionrole", CompanionRole(npc, role))
}

func (a *Agent) CompanionAttack(ctx context.Context, target string) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionorder", CompanionAttack(target))
}

func (a *Agent) CompanionMove(ctx context.Context, x, y int64) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionorder", CompanionMove(x, y))
}

func (a *Agent) CompanionStop(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionorder", CompanionStop())
}

func (a *Agent) CompanionClear(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionorder", CompanionClear())
}

func (a *Agent) CompanionUseAbility(ctx context.Context, slot int, target string) (*pb.IntentResult, error) {
	return a.Do(ctx, "companionorder", CompanionUseAbility(slot, target))
}

// Loot takes a drop.
func (a *Agent) Loot(ctx context.Context, drop string) (*pb.IntentResult, error) {
	return a.Do(ctx, "loot", Loot(drop))
}

// UseDoor crosses a zone line or enters or leaves an instance. When it is
// accepted the connection follows the character with a snapshot of the other
// space (WaitSpace).
func (a *Agent) UseDoor(ctx context.Context, door string) (*pb.IntentResult, error) {
	return a.Do(ctx, "door", UseDoor(door))
}

// Release gives up the body of a dead character; it respawns at the zone's
// start point after the zone's delay, with full health and no penalty.
// A living character is denied with the reason not_dead. Wait for the respawn
// with WaitEvent (kind "respawned").
func (a *Agent) Release(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "release", Release())
}

// OpenInstance asks for an instance of the zone the character is in, from one
// of the presets the zone map lists (ZoneMap().GetInstancePresets()). An
// accepted intent means the request was taken: the instance_opened event
// (WaitEvent kind "instance_opened"; its instance field names the instance) or
// instance_open_failed follows. Enter with UseDoor on the preset's entrance,
// up to its party cap; the instance ends when cleared, abandoned or expired
// (event "instance_ended"), and hands back whoever is still inside.
func (a *Agent) OpenInstance(ctx context.Context, preset string) (*pb.IntentResult, error) {
	return a.Do(ctx, "instance", InstanceOpen(preset))
}

// CurrentInstance asks what opening the preset, or joining another group's
// instance, would replace (a dry-run instance_open): nothing opens and nothing
// is paid. The instance_current event answers.
func (a *Agent) CurrentInstance(ctx context.Context, preset string) (*pb.IntentResult, error) {
	return a.Do(ctx, "instance", InstanceDryRun(preset))
}

// LeaveInstance gives up the character's place in its instance; inside, it is
// taken to the entrance. An instance with no place left ends at once.
func (a *Agent) LeaveInstance(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "instance", InstanceLeave())
}

// CloseInstance ends the character's instance for everyone: instance_closing
// warns those inside, and it ends after the countdown. Only the group's leader
// may (not_leader).
func (a *Agent) CloseInstance(ctx context.Context) (*pb.IntentResult, error) {
	return a.Do(ctx, "instance", InstanceClose())
}

// SubmitPlan sends the character's plan for the next round of a turn-based
// instance. The result is the plan's durable receipt: accepted
// means the plan counts, even if this connection is lost at once. A real-time
// space denies it with not_turn_based, a round whose deadline has fired with
// round_closed. Replace the plan by submitting another before the round seals.
func (a *Agent) SubmitPlan(ctx context.Context, steps ...Step) (*pb.IntentResult, error) {
	return a.Do(ctx, "plan", TurnSubmit(steps...))
}

// SubmitPlanFor sends the turn-based plan of another character of the account
// that is online in the same space (directed play).
func (a *Agent) SubmitPlanFor(ctx context.Context, character string, steps ...Step) (*pb.IntentResult, error) {
	return a.Do(ctx, "plan", For(character, TurnSubmit(steps...)))
}

// DoFor sends an intent for another character of the account that is online in
// the same space and waits for its result (directed play).
func (a *Agent) DoFor(ctx context.Context, character, prefix string, body Intent) (*pb.IntentResult, error) {
	return a.Do(ctx, prefix, For(character, body))
}

// SubmitStandIn sends a plan marked as a stand-in for the player: it
// plays the round only if the player has submitted none of their own when the
// deadline fires. With no stand-in the character takes the safe default (it
// stays put and starts nothing).
func (a *Agent) SubmitStandIn(ctx context.Context, steps ...Step) (*pb.IntentResult, error) {
	return a.Do(ctx, "standin", StandIn(steps...))
}

// Round is the turn-based round the character last heard of, or nil (a
// real-time space, or no round event yet). The state is a copy.
func (a *Agent) Round() *RoundState {
	r := a.Replica()
	if r == nil || r.Round == nil {
		return nil
	}
	rd := *r.Round
	rd.Submitted = append([]string(nil), rd.Submitted...)
	rd.Plays = maps.Clone(rd.Plays)
	return &rd
}

// WaitRound waits for a round to be open (a round_started the character has
// not seen resolved) and returns it.
func (a *Agent) WaitRound(ctx context.Context) (*RoundState, error) {
	if err := a.Until(ctx, "an open round", func(r *Replica) bool { return r.Round != nil && r.Round.Open }); err != nil {
		return nil, err
	}
	return a.Round(), nil
}

// Logout leaves the world and waits for the server to end the connection.
func (a *Agent) Logout(ctx context.Context) error {
	if a.LoggedOut() {
		return ErrLoggedOut
	}
	c := a.Client()
	if err := c.Logout(ctx); err != nil {
		return err
	}
	status, reason, err := c.EndedWithReason(ctx)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.loggedOut = true
	a.mu.Unlock()
	if status != websocket.StatusNormalClosure || reason != "logged_out" {
		return fmt.Errorf("after the logout the connection ended with status %d, %q; want a normal closure, logged_out", status, reason)
	}
	return nil
}

// Close ends the connection without a logout: the character stays in the
// world until the server times it out, and a new Login can take it over.
func (a *Agent) Close() {
	a.mu.Lock()
	a.closed = true
	c := a.c
	a.mu.Unlock()
	c.Close()
}

// Replica returns a copy of the character's current view, or nil before the
// first snapshot.
func (a *Agent) Replica() *Replica { return a.Client().Replica() }

// ZoneMap is the static geometry of the space the character is in (walls,
// doors, bounds, view radius), or nil before it has arrived.
func (a *Agent) ZoneMap() *pb.ZoneMap { return a.Client().ZoneMap() }

// WaitZoneMap waits for the zone map of the space (any space if empty).
func (a *Agent) WaitZoneMap(ctx context.Context, space string) (*pb.ZoneMap, error) {
	return a.Client().WaitZoneMap(ctx, space)
}

// LastSeq is the number of the last event seen. Numbers begin again in each
// space the character enters: to wait for what comes next, hold a Cursor.
func (a *Agent) LastSeq() uint64 { return a.Client().LastSeq() }

// Cursor is the place in the event log now (see Cursor): an event that arrives
// from here on is after it, whatever space it comes from.
func (a *Agent) Cursor() Cursor { return a.Client().Cursor() }

// CursorAfter is the place just after the event numbered seq, read in the
// visit to a space that number belongs to (Client.CursorAfter).
func (a *Agent) CursorAfter(seq uint64) Cursor { return a.Client().CursorAfter(seq) }

// WaitEventSince waits for an event after the cursor for which pred holds, and
// returns it with the cursor just after it. A lost connection is brought back
// and the wait goes on: the log carries over, so the cursor still holds.
func (a *Agent) WaitEventSince(ctx context.Context, what string, since Cursor, pred func(*pb.Event) bool) (*pb.Event, Cursor, error) {
	for {
		e, at, err := a.Client().WaitEventSince(ctx, what, since, pred)
		if err == nil {
			return e, at, nil
		}
		if !a.mendable(ctx) {
			return nil, since, err
		}
	}
}

// WaitKindSince is WaitKind from a cursor.
func (a *Agent) WaitKindSince(ctx context.Context, kind string, since Cursor, pred func(*pb.Event) bool) (*pb.Event, Cursor, error) {
	return a.WaitEventSince(ctx, "an event of kind "+kind, since, func(e *pb.Event) bool {
		return (kind == "" || EventKind(e) == kind) && (pred == nil || pred(e))
	})
}

// WaitOrSince is Client.WaitOrSince; a lost connection is brought back and the
// wait goes on.
func (a *Agent) WaitOrSince(ctx context.Context, what string, since Cursor, match func(*pb.Event) bool, cond func(*Replica) bool, wake func(*pb.Event) bool) (found, woke *pb.Event, at Cursor, err error) {
	for {
		found, woke, at, err = a.Client().WaitOrSince(ctx, what, since, match, cond, wake)
		if err == nil {
			return found, woke, at, nil
		}
		if !a.mendable(ctx) {
			return nil, nil, since, err
		}
	}
}

// WaitKind waits for an event of the kind ("combat", "reward" ...) numbered
// after the given one, which also satisfies pred if pred is not nil.
func (a *Agent) WaitKind(ctx context.Context, kind string, after uint64, pred func(*pb.Event) bool) (*pb.Event, error) {
	return a.waitEvent(ctx, "an event of kind "+kind, after, func(e *pb.Event) bool {
		return (kind == "" || EventKind(e) == kind) && (pred == nil || pred(e))
	})
}

// WaitEvent waits for an event numbered after the given one for which pred
// holds. A lost connection is brought back and the wait goes on.
func (a *Agent) WaitEvent(ctx context.Context, what string, after uint64, pred func(*pb.Event) bool) (*pb.Event, error) {
	return a.waitEvent(ctx, what, after, pred)
}

func (a *Agent) waitEvent(ctx context.Context, what string, after uint64, pred func(*pb.Event) bool) (*pb.Event, error) {
	// The number is read once, at the call: a wait that goes on into another
	// space keeps the place it began at.
	e, _, err := a.WaitEventSince(ctx, what, a.CursorAfter(after), pred)
	return e, err
}

// WaitOr is Client.WaitOr; a lost connection is brought back and the wait goes on.
func (a *Agent) WaitOr(ctx context.Context, what string, after uint64, match func(*pb.Event) bool, cond func(*Replica) bool, wake func(*pb.Event) bool) (found, woke *pb.Event, err error) {
	found, woke, _, err = a.WaitOrSince(ctx, what, a.CursorAfter(after), match, cond, wake)
	return found, woke, err
}

// Until waits for a condition on the character's view. A lost connection is
// brought back and the wait goes on.
func (a *Agent) Until(ctx context.Context, what string, pred func(*Replica) bool) error {
	for {
		err := a.Client().Until(ctx, what, pred)
		if err == nil {
			return nil
		}
		if !a.mendable(ctx) {
			return err
		}
	}
}

// mendable brings a lost connection back and reports whether the caller
// should go on waiting.
func (a *Agent) mendable(ctx context.Context) bool {
	if ctx.Err() != nil || a.LoggedOut() {
		return false
	}
	if closed, _ := a.Client().Closed(); !closed {
		return false
	}
	return a.Reconnect(ctx) == nil
}

// Mend brings the connection back if it was lost, as an intent would on the
// way: a call that only reads or asks the server something goes
// through it first, so the call after a server restart works and a view read
// after it is the world's, not the one the connection left behind. It is nil
// when the connection is up or came back; an error says the connection is
// down and could not be brought back (Down then says so too). It does nothing
// after a logout or Close.
func (a *Agent) Mend(ctx context.Context) error {
	if a.LoggedOut() {
		return ErrLoggedOut
	}
	a.mu.Lock()
	closedByUs := a.closed
	a.mu.Unlock()
	if closedByUs {
		return nil
	}
	if closed, _ := a.Client().Closed(); !closed && !(a.selectedNow() && a.Client().Unselected()) {
		return nil
	}
	return a.Reconnect(ctx)
}

// selectedNow says whether a character was selected on the connection.
func (a *Agent) selectedNow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.selected
}

// Mended runs f on the connection, mended first (Mend); if f fails because
// the connection was lost under it, the connection is brought back and f runs
// once more, on the new one.
func (a *Agent) Mended(ctx context.Context, f func(*Client) error) error {
	if err := a.Mend(ctx); err != nil {
		return err
	}
	err := f(a.Client())
	if err != nil && a.mendable(ctx) {
		err = f(a.Client())
	}
	return err
}

// Down says whether the connection is lost and has not been brought back: the
// replica then is the world as it was when the connection dropped.
func (a *Agent) Down() bool {
	if a.LoggedOut() {
		return false
	}
	closed, _ := a.Client().Closed()
	return closed
}

// FreshReconnects is how many of the reconnects found the session gone (the
// server had restarted, say) and took the character's view afresh: what
// happened while the connection was down was not replayed.
func (a *Agent) FreshReconnects() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.fresh
}

// WaitSpace waits for a snapshot of a space other than from: the connection
// followed the character through a door.
func (a *Agent) WaitSpace(ctx context.Context, from string) (*pb.Snapshot, error) {
	return a.Client().WaitSpace(ctx, from)
}

// ReconnectLost is Reconnect for a client that watches the connection: lost is
// the Client it saw end. If a call has already mended the connection (Do
// reconnects on its own) the agent has a newer client and nothing is done, so
// two mends do not drop each other's fresh connection.
func (a *Agent) ReconnectLost(ctx context.Context, lost *Client) error {
	if a.Client() != lost {
		return nil
	}
	return a.Reconnect(ctx)
}
