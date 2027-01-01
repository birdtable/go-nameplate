package notify_test

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

// busVariable holds the address of the session bus.
const busVariable = "DBUS_SESSION_BUS_ADDRESS"

// signIn is the name that standIn.silent gives to the sign-in, which is no call.
const signIn = "sign-in"

// standIn is a session bus with the desktop's notification service on it, as far as Send needs the two.
type standIn struct {
	address  string
	refuse   map[string]string // the bus error that a call gets, by the call's name
	listener net.Listener
	running  sync.WaitGroup

	lock   sync.Mutex // for what follows
	can    []string   // what GetCapabilities answers
	silent string     // the call that gets no answer
	hang   func()     // what happens when that call has come
	calls  []*dbus.Message
}

// start opens the stand-in's socket. A test then sets busVariable to its address.
func start(t *testing.T, s *standIn) *standIn {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bus")
	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	s.listener, s.address = listener, "unix:path="+path
	s.running.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s.running.Go(func() { s.serve(conn) })
		}
	})
	t.Cleanup(func() { s.stop() })
	return s
}

// stop takes no new connection, waits until each one has ended, and returns every call that came.
func (s *standIn) stop() []*dbus.Message {
	s.listener.Close()
	s.running.Wait()
	return s.calls
}

// names returns the names of the calls.
func names(calls []*dbus.Message) []string {
	var all []string
	for _, call := range calls {
		all = append(all, call.Headers[dbus.FieldMember].Value().(string))
	}
	return all
}

// last returns what the newest notification holds.
func (s *standIn) last(t *testing.T) (name, title, text string) {
	t.Helper()
	s.lock.Lock()
	defer s.lock.Unlock()
	if len(s.calls) == 0 || names(s.calls)[len(s.calls)-1] != "Notify" {
		t.Fatalf("the newest call of %q is no Notify", names(s.calls))
	}
	body := s.calls[len(s.calls)-1].Body
	return body[0].(string), body[3].(string), body[4].(string)
}

// unanswered returns what happens when the call of this name has come, and nil for one that gets an answer.
func (s *standIn) unanswered(name string) func() {
	s.lock.Lock()
	defer s.lock.Unlock()
	if name != s.silent {
		return nil
	}
	return s.hang
}

// serve answers one connection until its other end closes it.
func (s *standIn) serve(conn net.Conn) {
	defer conn.Close()
	in := bufio.NewReader(conn)
	if hang := s.unanswered(signIn); hang != nil {
		hang()
		io.Copy(io.Discard, in)
		return
	}
	if !signedIn(in, conn) {
		return
	}
	for {
		call, err := dbus.DecodeMessage(in)
		if err != nil {
			return
		}
		s.lock.Lock()
		s.calls = append(s.calls, call)
		s.lock.Unlock()
		name := call.Headers[dbus.FieldMember].Value().(string)
		if hang := s.unanswered(name); hang != nil {
			hang()
			continue
		}
		if err := s.answer(name, call.Serial()).EncodeTo(conn, binary.LittleEndian); err != nil {
			return
		}
	}
}

// signedIn plays the bus's side of the sign-in, and is false when the other end leaves it.
func signedIn(in *bufio.Reader, out io.Writer) bool {
	if _, err := in.ReadByte(); err != nil { // the NUL that comes first
		return false
	}
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return false
		}
		answer := "ERROR\r\n"
		switch {
		case line == "BEGIN\r\n":
			return true
		case line == "AUTH\r\n":
			answer = "REJECTED EXTERNAL\r\n"
		case strings.HasPrefix(line, "AUTH EXTERNAL"):
			answer = "OK 0123456789abcdef0123456789abcdef\r\n"
		}
		if _, err := io.WriteString(out, answer); err != nil {
			return false
		}
	}
}

// answer is the message that the call of this name and serial gets.
func (s *standIn) answer(name string, serial uint32) *dbus.Message {
	m := &dbus.Message{
		Type:    dbus.TypeMethodReply,
		Headers: map[dbus.HeaderField]dbus.Variant{dbus.FieldReplySerial: dbus.MakeVariant(serial)},
	}
	if refusal := s.refuse[name]; refusal != "" {
		m.Type = dbus.TypeError
		m.Headers[dbus.FieldErrorName] = dbus.MakeVariant(refusal)
		return m
	}
	switch name {
	case "Hello":
		m.Body = []any{":1.1"}
	case "GetCapabilities":
		s.lock.Lock()
		m.Body = []any{s.can}
		s.lock.Unlock()
	case "Notify":
		m.Body = []any{uint32(1)}
	}
	m.Headers[dbus.FieldSignature] = dbus.MakeVariant(dbus.SignatureOf(m.Body...))
	return m
}
