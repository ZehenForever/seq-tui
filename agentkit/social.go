// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
	"google.golang.org/protobuf/proto"
)

// Playing together (M9): chat, parties, who is online, friends and mutes.
// None of it is an intent: a request goes out as a Social message under its
// own request id and is answered by one SocialResult, after the data it asks
// for (a who list, a friends list, the party). Chat arrives as it is said and
// is kept in a log; the party and the notices are kept too, so a client or an
// agent can look at them after the fact. Chat is not an event: it has no
// number in the event stream; a say, a party line and a tell carry a number of
// their own (ChatMessage.seq) and a resume repeats the ones missed.

// socialState is what a Client keeps of playing together.
type socialState struct {
	// chat and notices are the last lines and notices (bounds.go); chatBase
	// and noticeBase how many were dropped from their fronts.
	chat       []*pb.ChatMessage
	chatBase   int
	noticeBase int
	// answers forget the answers to requests, oldest first (answered).
	answers []func()
	// lastChat is the number of the last numbered line received: what a resume
	// names. Each space's stream numbers the lines from 1, so a
	// crossing (space_changed) sets it back to 0.
	lastChat uint64
	party    *pb.PartyState
	notices  []*pb.SocialNotice
	// announcements are the server-wide announcements a game master sent, oldest first.
	announcements []string
	// news are the world's news lines (an announcement of kind "news"), oldest first.
	news []string
	// queue is the login queue's last word while the connection waits to enter
	// (an announcement of kind "queue"), queueFirst the first place it
	// was told and queueAt when; queue is cleared by the snapshot that lets it in.
	queue      string
	queueFirst int
	queueAt    time.Time
	// roll is the Roll of the Hearth as last read at its board, and rolls how many were received.
	roll        *pb.RollBoard
	rolls       int
	results     map[string]*pb.SocialResult
	who         map[string]*pb.WhoList
	friends     map[string]*pb.FriendList
	whois       map[string]*pb.WhoisReply
	status      string           // the character's own optional status
	settings    *pb.ChatSettings // the character's chat settings, as last told
	gm          bool             // the server said the account may use GM commands
	itemSearch  map[string]*pb.ItemSearchReply
	itemDetails map[string]*pb.ItemDetails
	releaseLog  map[string]*pb.ReleaseLogReply
	assignments map[string]*pb.AssignmentsReply   // the answers about offline assignments, by request
	shows       map[string]*pb.ShowCharacterReply // the answers to show_character, by request
}

func (s *socialState) apply(m *pb.ServerMessage) {
	switch b := m.GetBody().(type) {
	case *pb.ServerMessage_Chat:
		var n int
		s.chat, n = keepLast(append(s.chat, b.Chat), chatKeep)
		s.chatBase += n
		if n := b.Chat.GetSeq(); n != 0 {
			s.lastChat = n
		}
	case *pb.ServerMessage_Party:
		s.party = b.Party
	case *pb.ServerMessage_PartyVitals:
		// Only the fields that changed. The party is replaced, never edited,
		// so a Party() already handed out stays as it was.
		if s.party == nil {
			return
		}
		next := proto.Clone(s.party).(*pb.PartyState)
		for _, mi := range next.GetMembers() {
			if mi.GetName() != b.PartyVitals.GetName() {
				continue
			}
			v := b.PartyVitals
			if v.Hp != nil {
				mi.Hp = v.GetHp()
			}
			if v.MaxHp != nil {
				mi.MaxHp = v.GetMaxHp()
			}
			if v.Mana != nil {
				mi.Mana = v.GetMana()
			}
			if v.MaxMana != nil {
				mi.MaxMana = v.GetMaxMana()
			}
		}
		s.party = next
	case *pb.ServerMessage_Status:
		s.status = b.Status.GetStatus()
	case *pb.ServerMessage_ChatSettings:
		s.settings = b.ChatSettings
	case *pb.ServerMessage_GmStatus:
		s.gm = b.GmStatus.GetGm()
	case *pb.ServerMessage_ItemSearch:
		answered(s, &s.itemSearch, b.ItemSearch.GetRequestId(), b.ItemSearch)
	case *pb.ServerMessage_ItemDetails:
		answered(s, &s.itemDetails, b.ItemDetails.GetRequestId(), b.ItemDetails)
	case *pb.ServerMessage_ShowCharacter:
		answered(s, &s.shows, b.ShowCharacter.GetRequestId(), b.ShowCharacter)
	case *pb.ServerMessage_ReleaseLog:
		answered(s, &s.releaseLog, b.ReleaseLog.GetRequestId(), b.ReleaseLog)
	case *pb.ServerMessage_Assignments:
		answered(s, &s.assignments, b.Assignments.GetRequestId(), b.Assignments)
	case *pb.ServerMessage_Announcement:
		if b.Announcement.GetKind() == QueueKind {
			s.queue = b.Announcement.GetText()
			if s.queueFirst == 0 {
				s.queueFirst, s.queueAt = QueuePlace(s.queue), time.Now()
			}
			break
		}
		if b.Announcement.GetKind() == "news" {
			s.news = append(s.news, b.Announcement.GetText())
			break
		}
		s.announcements = append(s.announcements, b.Announcement.GetText())
	case *pb.ServerMessage_Roll:
		s.roll, s.rolls = b.Roll, s.rolls+1
	case *pb.ServerMessage_Notice:
		var n int
		s.notices, n = keepLast(append(s.notices, b.Notice), noticeKeep)
		s.noticeBase += n
	case *pb.ServerMessage_SocialResult:
		answered(s, &s.results, b.SocialResult.GetRequestId(), b.SocialResult)
	case *pb.ServerMessage_Who:
		answered(s, &s.who, b.Who.GetRequestId(), b.Who)
	case *pb.ServerMessage_Whois:
		answered(s, &s.whois, b.Whois.GetRequestId(), b.Whois)
	case *pb.ServerMessage_Friends:
		answered(s, &s.friends, b.Friends.GetRequestId(), b.Friends)
	}
}

// SocialRequest is one request about playing together, built by the
// constructors below.
type SocialRequest func(*pb.Social)

// ChatSay, ChatParty, ChatTell and ChatOOC are the four channels.
func ChatSay(text string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Chat{Chat: &pb.Chat{Channel: "say", Text: text}} }
}

func ChatParty(text string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Chat{Chat: &pb.Chat{Channel: "party", Text: text}} }
}

func ChatTell(to, text string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Chat{Chat: &pb.Chat{Channel: "tell", To: to, Text: text}} }
}

// ChatOOC speaks on the server-wide out-of-character channel.
func ChatOOC(text string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Chat{Chat: &pb.Chat{Channel: "ooc", Text: text}} }
}

// SetOOC switches the character's hearing and speaking on the ooc channel on or off.
func SetOOC(on bool) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Ooc{Ooc: &pb.SetOOC{On: on}} }
}

// WhoisOf asks for one character's public card.
func WhoisOf(name string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Whois{Whois: &pb.Whois{Name: name}} }
}

// BugOf files a bug with the game masters; an agent says so ("agent").
func BugOf(text string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Bug{Bug: &pb.Bug{Text: text, Client: "agent"}} }
}

// BugFrom and FeedbackFrom are BugOf and FeedbackOf for a client that is not an agent:
// client is "tui", "web" or "browser".
func BugFrom(text, client string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Bug{Bug: &pb.Bug{Text: text, Client: client}} }
}

// FeedbackFrom: see BugFrom.
func FeedbackFrom(text, client string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Feedback{Feedback: &pb.Feedback{Text: text, Client: client}} }
}

// FeedbackOf files feedback with the game masters: an idea, balance, how
// something feels; an agent says so ("agent").
func FeedbackOf(text string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Feedback{Feedback: &pb.Feedback{Text: text, Client: "agent"}} }
}

// ReportKinds are what a player's report may be about, in the order they are offered: safety is
// somebody's safety, a child's or a threat to a real person. The server keeps a report with no
// kind, or one it does not know, as other.
var ReportKinds = []string{"harassment", "spam", "cheating", "name", "safety", "other"}

// ReportOf files a report of a character with the game masters; kind, if given, is what it is
// about (ReportKinds).
func ReportOf(name, reason string, kind ...string) SocialRequest {
	k := ""
	if len(kind) > 0 {
		k = kind[0]
	}
	return func(m *pb.Social) {
		m.Body = &pb.Social_Report{Report: &pb.Report{Name: name, Reason: reason, Kind: k}}
	}
}

// PartyDo is a party command: "invite", "accept", "decline", "kick" (each with
// a name; accept and decline may leave it empty), "leave" or "list".
func PartyDo(action, name string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Party{Party: &pb.PartyCommand{Action: action, Name: name}} }
}

// WhoIs lists the characters online; every filter is optional.
func WhoIs(zone, class string, minLevel, maxLevel uint32) SocialRequest {
	return func(m *pb.Social) {
		m.Body = &pb.Social_Who{Who: &pb.WhoQuery{Zone: zone, ClassId: class, MinLevel: minLevel, MaxLevel: maxLevel}}
	}
}

// FriendDo is a friends command: "add", "remove" (with a name) or "list".
func FriendDo(action, name string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Friend{Friend: &pb.FriendCommand{Action: action, Name: name}} }
}

// MuteDo is a mute command: "mute", "unmute" (with a name) or "list".
func MuteDo(action, name string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Mute{Mute: &pb.MuteCommand{Action: action, Name: name}} }
}

// Anonymous hides or shows the character's zone in who and friends lists.
func Anonymous(on bool) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Anonymous{Anonymous: &pb.SetAnonymous{On: on}} }
}

// Status sets the character's optional status: "away", "autopilot", or ""
// to clear it. It is the player's word, shown in who and the party; it carries
// no reward role and claims nothing about who or what is playing.
func Status(status string) SocialRequest {
	return func(m *pb.Social) { m.Body = &pb.Social_Status{Status: &pb.SetStatus{Status: status}} }
}

var socialIDs atomic.Uint64

// Social sends the request and waits for its answer. The answer is a result
// like any other: a refusal is in it (Ok false, with a Reason), not an error.
func (c *Client) Social(ctx context.Context, req SocialRequest) (*pb.SocialResult, error) {
	id := fmt.Sprintf("s%d", socialIDs.Add(1))
	m := &pb.Social{RequestId: id}
	req(m)
	c.mu.Lock()
	errs := len(c.errs)
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Social{Social: m}}); err != nil {
		return nil, err
	}
	var res *pb.SocialResult
	if err := c.wait(ctx, "the answer to a social request", false, func() bool {
		res = c.soc.results[id]
		return res != nil || len(c.errs) > errs
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if res == nil {
		return nil, fmt.Errorf("social request refused: %v", c.errs[len(c.errs)-1])
	}
	return res, nil
}

// Chat returns the lines of chat kept, oldest first. Its length is no position
// in the log once it has been trimmed: a reader that keeps one uses ChatSince.
func (c *Client) Chat() []*pb.ChatMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.ChatMessage(nil), c.soc.chat...)
}

// Party is the party the character is in as the server last said (an empty id:
// none), or nil before the server has said.
func (c *Client) Party() *pb.PartyState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.party
}

// Status is the character's own optional status, as the server last told it.
func (c *Client) Status() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.status
}

// Notices are the social notices received (invitations, who joined or left,
// friends coming and going), oldest first.
func (c *Client) Notices() []*pb.SocialNotice {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.SocialNotice(nil), c.soc.notices...)
}

// Announcements are the server-wide announcements received, oldest first.
// A resume keeps them.
func (c *Client) Announcements() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.soc.announcements...)
}

// News are the world's news lines received, oldest first: a character's gate kill at the level cap,
// its Rekindling or a vow kept, as the content words them. A game master's announcements are not among them.
func (c *Client) News() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.soc.news...)
}

// Roll is the Roll of the Hearth as the character last read it at its board, nil before it has.
func (c *Client) Roll() *pb.RollBoard {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.roll
}

// rollsReceived is how many times the Roll was received.
func (c *Client) rollsReceived() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.rolls
}

// ChatSettings are the chat settings the server last told of the character: sent when it
// enters the world and whenever one changes. Nil until the server has told (an older server never does).
func (c *Client) ChatSettings() *pb.ChatSettings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.settings
}

// WhoList is the list that answered a who request, by the id of the result that followed it.
func (c *Client) WhoList(requestID string) *pb.WhoList {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.who[requestID]
}

// WhoisReply is the card that answered a whois request, by the id of the result that followed it.
func (c *Client) WhoisReply(requestID string) *pb.WhoisReply {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.whois[requestID]
}

// FriendList is the list that answered a friends list request.
func (c *Client) FriendList(requestID string) *pb.FriendList {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.friends[requestID]
}

// WaitChat waits for a line of chat for which pred holds (nil: any) that
// arrived after the first `after` lines.
func (c *Client) WaitChat(ctx context.Context, after int, pred func(*pb.ChatMessage) bool) (*pb.ChatMessage, error) {
	var got *pb.ChatMessage
	err := c.wait(ctx, "a line of chat", false, func() bool {
		for _, m := range logFrom(c.soc.chat, c.soc.chatBase, after) {
			if pred == nil || pred(m) {
				got = m
				return true
			}
		}
		return false
	})
	return got, err
}

// WaitNotice waits for a notice of the kind (from the named character, if from
// is not empty) among those after the first `after`.
func (c *Client) WaitNotice(ctx context.Context, after int, kind, from string) (*pb.SocialNotice, error) {
	var got *pb.SocialNotice
	err := c.wait(ctx, "a notice "+kind, false, func() bool {
		for _, n := range logFrom(c.soc.notices, c.soc.noticeBase, after) {
			if n.GetKind() == kind && (from == "" || n.GetFrom() == from) {
				got = n
				return true
			}
		}
		return false
	})
	return got, err
}

// WaitParty waits for the party state to satisfy pred.
func (c *Client) WaitParty(ctx context.Context, what string, pred func(*pb.PartyState) bool) (*pb.PartyState, error) {
	var got *pb.PartyState
	err := c.wait(ctx, what, false, func() bool {
		got = c.soc.party
		return got != nil && pred(got)
	})
	return got, err
}

// --- the Agent's side: a lost connection is brought back before a request, never after ---

// Social sends a request about playing together and waits for its answer. A
// connection found closed is brought back first; a request already sent is not
// sent again (a chat line would be said twice).
func (a *Agent) Social(ctx context.Context, req SocialRequest) (*pb.SocialResult, error) {
	if a.LoggedOut() {
		return nil, ErrLoggedOut
	}
	if closed, _ := a.Client().Closed(); closed {
		if err := a.Reconnect(ctx); err != nil {
			return nil, err
		}
	}
	return a.Client().Social(ctx, req)
}

// Say speaks to the characters near the character in its zone.
func (a *Agent) Say(ctx context.Context, text string) (*pb.SocialResult, error) {
	return a.Social(ctx, ChatSay(text))
}

// OOC speaks on the server-wide out-of-character channel.
func (a *Agent) OOC(ctx context.Context, text string) (*pb.SocialResult, error) {
	return a.Social(ctx, ChatOOC(text))
}

// SetOOC switches the ooc channel on or off for the character.
func (a *Agent) SetOOC(ctx context.Context, on bool) (*pb.SocialResult, error) {
	return a.Social(ctx, SetOOC(on))
}

// Whois asks for a character's public card; the reply is nil when no character has the name.
func (a *Agent) Whois(ctx context.Context, name string) (*pb.WhoisReply, *pb.SocialResult, error) {
	res, err := a.Social(ctx, WhoisOf(name))
	if err != nil {
		return nil, nil, err
	}
	return a.Client().WhoisReply(res.GetRequestId()), res, nil
}

// Report files a report of a character with the game masters; kind, if given, is what it is about
// (ReportKinds). The server's words about it arrive as a notice of kind report_filed; when a game
// master has closed it, the notice report_answered says it was looked at.
func (a *Agent) Report(ctx context.Context, name, reason string, kind ...string) (*pb.SocialResult, error) {
	return a.Social(ctx, ReportOf(name, reason, kind...))
}

// FileReport reports a character with the game masters as File files a bug, and waits briefly for the
// server's words (report_filed), which Filed gives as Text. The thanks for a new report names no
// number and no field carries it, so Number and ShortID are set only where the words name
// one ("(report 12)", as a second report of the same player does). A refusal (empty, too_long,
// no_such_character, cannot_target_self, rate_limited, unavailable) is a Filed with Ok false.
func (a *Agent) FileReport(ctx context.Context, name, reason string, kind ...string) (Filed, error) {
	before := a.Client().NoticeCount()
	r, err := a.Report(ctx, name, reason, kind...)
	if err != nil {
		return Filed{}, err
	}
	if !r.GetOk() {
		return Filed{Reason: r.GetReason()}, nil
	}
	f := Filed{Ok: true}
	wctx, cancel := context.WithTimeout(ctx, filedWait)
	defer cancel()
	if n, err := a.Client().WaitNotice(wctx, before, "report_filed", ""); err == nil && n != nil {
		f.Text, f.Number = n.GetText(), ReportNumberIn(n.GetText())
		if f.ShortID = ShortIDIn(f.Text); f.ShortID == "" && f.Number > 0 {
			f.ShortID = fmt.Sprintf("RPT-%04d", f.Number)
		}
	}
	return f, nil
}

var reportNumberPattern = regexp.MustCompile(`\(report (\d+)\)`)

// ReportNumberIn is the report's number the server's words about a report name ("(report 12)"), 0 if none.
func ReportNumberIn(text string) int64 {
	m := reportNumberPattern.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	return n
}

// Bug files a bug with the game masters, with the character's place and the span of its
// session log. The server's words, with the bug's id, arrive as a notice of
// kind bug_filed.
func (a *Agent) Bug(ctx context.Context, text string) (*pb.SocialResult, error) {
	return a.Social(ctx, BugOf(text))
}

// Feedback files feedback with the game masters, which counts with bugs against the
// account's caps. The server's words, with the short id (FB-0042), arrive as
// a notice of kind feedback_filed.
func (a *Agent) Feedback(ctx context.Context, text string) (*pb.SocialResult, error) {
	return a.Social(ctx, FeedbackOf(text))
}

// PartyChat speaks to the party, wherever its members are.
func (a *Agent) PartyChat(ctx context.Context, text string) (*pb.SocialResult, error) {
	return a.Social(ctx, ChatParty(text))
}

// Tell speaks to one online character, wherever it is.
func (a *Agent) Tell(ctx context.Context, to, text string) (*pb.SocialResult, error) {
	return a.Social(ctx, ChatTell(to, text))
}

// Party runs a party command (see PartyDo).
func (a *Agent) Party(ctx context.Context, action, name string) (*pb.SocialResult, error) {
	return a.Social(ctx, PartyDo(action, name))
}

// Who lists the characters online and returns the list with the result.
func (a *Agent) Who(ctx context.Context, zone, class string, minLevel, maxLevel uint32) (*pb.WhoList, *pb.SocialResult, error) {
	res, err := a.Social(ctx, WhoIs(zone, class, minLevel, maxLevel))
	if err != nil {
		return nil, nil, err
	}
	return a.Client().WhoList(res.GetRequestId()), res, nil
}

// Friends runs a friends command; "list" returns the list too.
func (a *Agent) Friends(ctx context.Context, action, name string) (*pb.FriendList, *pb.SocialResult, error) {
	res, err := a.Social(ctx, FriendDo(action, name))
	if err != nil {
		return nil, nil, err
	}
	return a.Client().FriendList(res.GetRequestId()), res, nil
}

// Mute runs a mute command; "list" puts the muted names in the result.
func (a *Agent) Mute(ctx context.Context, action, name string) (*pb.SocialResult, error) {
	return a.Social(ctx, MuteDo(action, name))
}

// SetStatus sets the character's optional status: "away", "autopilot" or "".
func (a *Agent) SetStatus(ctx context.Context, status string) (*pb.SocialResult, error) {
	return a.Social(ctx, Status(status))
}

// Status is the character's own status, "" for none.
func (a *Agent) Status() string { return a.Client().Status() }

// SetAnonymous hides or shows the character's zone.
func (a *Agent) SetAnonymous(ctx context.Context, on bool) (*pb.SocialResult, error) {
	return a.Social(ctx, Anonymous(on))
}

// Chat, PartyState and Notices read what the character has been told.
func (a *Agent) Chat() []*pb.ChatMessage     { return a.Client().Chat() }
func (a *Agent) PartyState() *pb.PartyState  { return a.Client().Party() }
func (a *Agent) Notices() []*pb.SocialNotice { return a.Client().Notices() }

// ChatSettings are the character's chat settings as the server last told them (nil until it has).
func (a *Agent) ChatSettings() *pb.ChatSettings { return a.Client().ChatSettings() }

// Announcements are the server-wide announcements the character has been told of.
func (a *Agent) Announcements() []string { return a.Client().Announcements() }

// News are the world's news lines received, oldest first: see Client.News.
func (a *Agent) News() []string { return a.Client().News() }

// GM says whether the server told the connection that its account may use GM commands.
func (a *Agent) GM() bool { return a.Client().GM() }

// ItemSearch runs a game master's item search and returns its reply.
func (a *Agent) ItemSearch(ctx context.Context, req *pb.ItemSearch) (*pb.ItemSearchReply, error) {
	if a.LoggedOut() {
		return nil, ErrLoggedOut
	}
	if closed, _ := a.Client().Closed(); closed {
		if err := a.Reconnect(ctx); err != nil {
			return nil, err
		}
	}
	return a.Client().ItemSearch(ctx, req)
}

// Filed is what filing a bug or feedback came to: the answer, and, when the server filed it,
// its words and short id.
type Filed struct {
	Ok     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"` // the refusal's code, when not Ok
	// Text is what the server said in words (the notice that follows the answer); empty if it did not arrive in time.
	Text string `json:"text,omitempty"`
	// ShortID is BUG-0042, FB-0042 or RPT-0042, as the server's words name it.
	ShortID string `json:"short_id,omitempty"`
	// Number is a report's number as the server's words give it (FileReport); 0 for a bug or feedback.
	Number int64 `json:"number,omitempty"`
}

var shortIDPattern = regexp.MustCompile(`\b(?:BUG|FB|RPT)-\d{4,}\b`)

// ShortIDIn is the short id a server's words name ("" if none).
func ShortIDIn(text string) string { return shortIDPattern.FindString(text) }

const filedWait = 3 * time.Second

// File sends a bug (kind "bug") or feedback (kind "feedback") as the client, and waits briefly for
// the server's words, which carry the short id. A refusal is a Filed with Ok false.
func (a *Agent) File(ctx context.Context, kind, text, client string) (Filed, error) {
	req, notice := BugFrom(text, client), "bug_filed"
	if kind == "feedback" {
		req, notice = FeedbackFrom(text, client), "feedback_filed"
	}
	before := a.Client().NoticeCount()
	r, err := a.Social(ctx, req)
	if err != nil {
		return Filed{}, err
	}
	if !r.GetOk() {
		return Filed{Reason: r.GetReason()}, nil
	}
	f := Filed{Ok: true}
	wctx, cancel := context.WithTimeout(ctx, filedWait)
	defer cancel()
	if n, err := a.Client().WaitNotice(wctx, before, notice, ""); err == nil && n != nil {
		f.Text, f.ShortID = n.GetText(), ShortIDIn(n.GetText())
	}
	return f, nil
}
