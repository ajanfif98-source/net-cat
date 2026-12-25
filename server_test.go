package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// person is a fake user connected to the server under test.
type person struct {
	t      *testing.T
	conn   net.Conn
	reader *bufio.Reader
}

func startServer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0") // port 0: any free port
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go NewServer().Serve(listener)
	return listener.Addr().String()
}

func connect(t *testing.T, addr string) *person {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(10 * time.Second)) // a stuck test fails
	return &person{t, conn, bufio.NewReader(conn)}
}

// join connects, enters a name and gives the server a moment to add the
// person, so that people enter the room in the order the test calls join.
func join(t *testing.T, addr, name string) *person {
	t.Helper()
	p := connect(t, addr)
	p.expect(namePrompt)
	p.say(name)
	time.Sleep(100 * time.Millisecond)
	return p
}

func (p *person) say(line string) {
	p.t.Helper()
	if _, err := fmt.Fprintln(p.conn, line); err != nil {
		p.t.Fatal(err)
	}
}

// expect reads until text appears and returns everything read.
func (p *person) expect(text string) string {
	p.t.Helper()
	var got strings.Builder
	for !strings.HasSuffix(got.String(), text) {
		b, err := p.reader.ReadByte()
		if err != nil {
			p.t.Fatalf("waiting for %q, got %q: %v", text, got.String(), err)
		}
		got.WriteByte(b)
	}
	return got.String()
}

func TestFormatMessage(t *testing.T) {
	when := time.Date(2020, 1, 20, 15, 48, 41, 0, time.UTC)
	want := "[2020-01-20 15:48:41][Lee]: hi\n"
	if got := formatMessage(when, "Lee", "hi"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNameIsRequired(t *testing.T) {
	p := connect(t, startServer(t))
	if got := p.expect(namePrompt); got != welcome+namePrompt {
		t.Errorf("unexpected welcome: %q", got)
	}
	p.say("")
	p.expect(namePrompt)
	p.say("   ")
	p.expect(namePrompt)
}

func TestChat(t *testing.T) {
	addr := startServer(t)
	ann := join(t, addr, "Ann")
	ann.say("first")
	ann.say("second")

	// Bob gets the history when he joins, and Ann is told about him.
	bob := join(t, addr, "Bob")
	history := bob.expect("[Ann]: second\n")
	if !strings.Contains(history, "[Ann]: first\n") {
		t.Errorf("history is incomplete: %q", history)
	}
	// Ann's own messages would show up here if the server echoed them.
	if got := ann.expect("[System]: Bob has joined our chat.\n"); strings.Contains(got, "[Ann]") {
		t.Errorf("Ann received her own message: %q", got)
	}

	// Empty messages are not sent: Bob's next line is the real message.
	ann.say("")
	ann.say("   ")
	ann.say("third")
	if got := bob.expect("[Ann]: third\n"); strings.Count(got, "\n") != 1 {
		t.Errorf("Bob received extra lines: %q", got)
	}
}

func TestLeavingKeepsOthersConnected(t *testing.T) {
	addr := startServer(t)
	ann := join(t, addr, "Ann")
	ann.say("ready")
	bob := join(t, addr, "Bob")
	bob.expect("[Ann]: ready\n")
	cid := join(t, addr, "Cid")
	cid.expect("[Ann]: ready\n")

	ann.conn.Close()
	bob.expect("[System]: Ann has left our chat.\n")
	cid.expect("[System]: Ann has left our chat.\n")

	bob.say("still here")
	cid.expect("[Bob]: still here\n")
}

func TestConnectionLimit(t *testing.T) {
	addr := startServer(t)
	var people []*person
	for i := 0; i < maxConnections; i++ {
		p := connect(t, addr)
		p.expect(namePrompt)
		people = append(people, p)
	}

	extra := connect(t, addr)
	answer, err := io.ReadAll(extra.reader)
	if err != nil || !strings.Contains(string(answer), "chat is full") {
		t.Fatalf("extra client got %q, %v", answer, err)
	}

	// When someone leaves, the slot can be used again.
	people[0].conn.Close()
	for i := 0; i < 100; i++ {
		first, _ := connect(t, addr).reader.ReadString('\n')
		if first == "Welcome to TCP-Chat!\n" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the free slot was never given out")
}

// A client that stops reading must be dropped, not freeze the chat.
func TestFrozenClientIsDropped(t *testing.T) {
	addr := startServer(t)
	bob := join(t, addr, "Bob")
	join(t, addr, "Frozen") // never reads again
	bob.expect("Frozen has joined our chat.\n")
	ann := join(t, addr, "Ann")
	bob.expect("Ann has joined our chat.\n")

	go func() {
		line := strings.Repeat("x", 60000)
		for i := 0; i < 3000; i++ {
			if _, err := fmt.Fprintln(ann.conn, line); err != nil {
				return
			}
		}
	}()

	for {
		line, err := bob.reader.ReadString('\n')
		if err != nil {
			t.Fatalf("Bob was cut off: %v", err)
		}
		if strings.HasSuffix(line, "Frozen has left our chat.\n") {
			return
		}
	}
}
