package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// startTestServer binds to an available local port and starts acceptLoop in the background.
func startTestServer(t *testing.T, limit int) (*Server, string, func()) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	server := NewServer(listener.Addr().String(), limit)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.acceptLoop(listener)
	}()

	cleanup := func() {
		_ = listener.Close()
		<-done
	}

	return server, listener.Addr().String(), cleanup
}

// testClient wraps a TCP connection and buffered reader for integration tests.
type testClient struct {
	conn   net.Conn
	reader *bufio.Reader
}

func dialClient(t *testing.T, addr string) *testClient {
	t.Helper()

	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("failed to dial %s: %v", addr, err)
	}

	return &testClient{
		conn:   conn,
		reader: bufio.NewReader(conn),
	}
}

func (tc *testClient) close() {
	_ = tc.conn.Close()
}

func (tc *testClient) readUntilPrompt(t *testing.T, marker string) string {
	t.Helper()

	_ = tc.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var builder strings.Builder
	for {
		b, err := tc.reader.ReadByte()
		if err != nil {
			t.Fatalf("failed reading until %q (got %q): %v", marker, builder.String(), err)
		}
		builder.WriteByte(b)
		if strings.HasSuffix(builder.String(), marker) {
			return builder.String()
		}
	}
}

func (tc *testClient) sendLine(t *testing.T, line string) {
	t.Helper()

	_ = tc.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := fmt.Fprint(tc.conn, line+"\n"); err != nil {
		t.Fatalf("failed to send %q: %v", line, err)
	}
}

func (tc *testClient) readLine(t *testing.T) string {
	t.Helper()

	_ = tc.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	line, err := tc.reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read line: %v", err)
	}
	return strings.TrimRight(line, "\r\n")
}

func (tc *testClient) expectNoMessage(t *testing.T, wait time.Duration) {
	t.Helper()

	_ = tc.conn.SetReadDeadline(time.Now().Add(wait))
	line, err := tc.reader.ReadString('\n')
	if err == nil {
		t.Fatalf("expected no message, but received: %q", line)
	}
	netErr, ok := err.(net.Error)
	if !ok || !netErr.Timeout() {
		t.Fatalf("expected timeout while waiting for no message, got: %v", err)
	}
}

func connectAndJoin(t *testing.T, addr, name string) *testClient {
	t.Helper()

	client := dialClient(t, addr)
	client.readUntilPrompt(t, "[ENTER YOUR NAME]: ")
	client.sendLine(t, name)
	return client
}

func waitForCondition(t *testing.T, description string, check func() bool) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for condition: %s", description)
}

func TestParsePort(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantPort  string
		wantError bool
	}{
		{name: "no args defaults to 8989", args: []string{}, wantPort: "8989"},
		{name: "valid custom port", args: []string{"8080"}, wantPort: "8080"},
		{name: "minimum port", args: []string{"1"}, wantPort: "1"},
		{name: "maximum port", args: []string{"65535"}, wantPort: "65535"},
		{name: "too many args", args: []string{"8080", "9090"}, wantError: true},
		{name: "empty port string", args: []string{""}, wantError: true},
		{name: "zero port", args: []string{"0"}, wantError: true},
		{name: "port above max", args: []string{"65536"}, wantError: true},
		{name: "huge overflow port", args: []string{"99999999999999999999999"}, wantError: true},
		{name: "letters in port", args: []string{"abc"}, wantError: true},
		{name: "mixed chars in port", args: []string{"80a8"}, wantError: true},
		{name: "negative port", args: []string{"-8080"}, wantError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parsePort(tc.args)
			if tc.wantError {
				if err == nil {
					t.Fatalf("parsePort(%v) expected error, got port %q", tc.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parsePort(%v) unexpected error: %v", tc.args, err)
			}
			if got != tc.wantPort {
				t.Fatalf("parsePort(%v) = %q, want %q", tc.args, got, tc.wantPort)
			}
		})
	}
}

func TestMessageFormat(t *testing.T) {
	fixedTime := time.Date(2026, 12, 24, 23, 5, 9, 0, time.UTC)

	chat := Message{
		Timestamp: fixedTime,
		Sender:    "alice",
		Text:      "hello world",
	}
	wantChat := "[2026-12-24 23:05:09][alice]: hello world"
	if got := chat.Format(); got != wantChat {
		t.Fatalf("chat.Format() = %q, want %q", got, wantChat)
	}

	sys := Message{
		Timestamp: fixedTime,
		Sender:    systemSender,
		Text:      "alice has joined our chat.",
	}
	wantSys := "[2026-12-24 23:05:09][System]: alice has joined our chat."
	if got := sys.Format(); got != wantSys {
		t.Fatalf("sys.Format() = %q, want %q", got, wantSys)
	}
}

func TestWelcomeBannerAndEmptyUsername(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	client := dialClient(t, addr)
	defer client.close()

	banner := client.readUntilPrompt(t, "[ENTER YOUR NAME]: ")
	if !strings.Contains(banner, "Welcome to TCP-Chat!") {
		t.Fatalf("welcome banner missing greeting: %q", banner)
	}
	if !strings.Contains(banner, "_nnnn_") {
		t.Fatalf("welcome banner missing Linux logo: %q", banner)
	}

	// Empty and whitespace-only usernames must be rejected.
	client.sendLine(t, "")
	reply := client.readUntilPrompt(t, "[ENTER YOUR NAME]: ")
	if !strings.Contains(reply, "Name cannot be empty.") {
		t.Fatalf("expected empty name warning, got %q", reply)
	}

	client.sendLine(t, "   \t  ")
	reply = client.readUntilPrompt(t, "[ENTER YOUR NAME]: ")
	if !strings.Contains(reply, "Name cannot be empty.") {
		t.Fatalf("expected whitespace name warning, got %q", reply)
	}

	// Valid name is accepted.
	client.sendLine(t, "alice")
	waitForCondition(t, "alice registered", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == 1
	})
}

func TestMessagingNoEchoAndEmptyMessages(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	alice := connectAndJoin(t, addr, "alice")
	defer alice.close()
	waitForCondition(t, "alice joined", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == 1
	})

	bob := connectAndJoin(t, addr, "bob")
	defer bob.close()

	joinNotice := alice.readLine(t)
	if !strings.HasSuffix(joinNotice, "[System]: bob has joined our chat.") {
		t.Fatalf("unexpected join notice: %q", joinNotice)
	}

	// Empty and whitespace-only messages must not be broadcast.
	alice.sendLine(t, "")
	alice.sendLine(t, "     ")
	bob.expectNoMessage(t, 120*time.Millisecond)

	// Normal message goes to Bob only, not back to Alice.
	alice.sendLine(t, "hello bob")
	received := bob.readLine(t)
	if !strings.HasSuffix(received, "][alice]: hello bob") {
		t.Fatalf("unexpected message received by bob: %q", received)
	}
	alice.expectNoMessage(t, 120*time.Millisecond)
}

func TestChatHistorySentToNewClient(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	alice := connectAndJoin(t, addr, "alice")
	defer alice.close()
	waitForCondition(t, "alice joined", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == 1
	})

	bob := connectAndJoin(t, addr, "bob")
	defer bob.close()
	_ = alice.readLine(t) // bob join notice

	alice.sendLine(t, "first message")
	_ = bob.readLine(t)

	bob.sendLine(t, "second message")
	_ = alice.readLine(t)

	// Charlie joins after two messages and must receive both in order.
	charlie := connectAndJoin(t, addr, "charlie")
	defer charlie.close()

	h1 := charlie.readLine(t)
	h2 := charlie.readLine(t)
	if !strings.HasSuffix(h1, "][alice]: first message") {
		t.Fatalf("unexpected first history line: %q", h1)
	}
	if !strings.HasSuffix(h2, "][bob]: second message") {
		t.Fatalf("unexpected second history line: %q", h2)
	}

	// Existing clients receive Charlie's join notification.
	if got := alice.readLine(t); !strings.HasSuffix(got, "[System]: charlie has joined our chat.") {
		t.Fatalf("alice got unexpected join notice: %q", got)
	}
	if got := bob.readLine(t); !strings.HasSuffix(got, "[System]: charlie has joined our chat.") {
		t.Fatalf("bob got unexpected join notice: %q", got)
	}
}

func TestDisconnectDoesNotAffectOtherClients(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	alice := connectAndJoin(t, addr, "alice")
	waitForCondition(t, "alice joined", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == 1
	})

	bob := connectAndJoin(t, addr, "bob")
	defer bob.close()
	_ = alice.readLine(t) // bob join notice

	charlie := connectAndJoin(t, addr, "charlie")
	defer charlie.close()
	_ = alice.readLine(t) // charlie join notice
	_ = bob.readLine(t)   // charlie join notice

	// Alice disconnects abruptly.
	alice.close()

	if got := bob.readLine(t); !strings.HasSuffix(got, "[System]: alice has left our chat.") {
		t.Fatalf("bob got unexpected leave notice: %q", got)
	}
	if got := charlie.readLine(t); !strings.HasSuffix(got, "[System]: alice has left our chat.") {
		t.Fatalf("charlie got unexpected leave notice: %q", got)
	}

	// Bob and Charlie can still chat normally.
	bob.sendLine(t, "still here")
	if got := charlie.readLine(t); !strings.HasSuffix(got, "][bob]: still here") {
		t.Fatalf("charlie failed to receive post-disconnect message: %q", got)
	}
}

func TestMaxClientsLimit(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	clients := make([]*testClient, 0, maxClients)
	for i := 0; i < maxClients; i++ {
		c := connectAndJoin(t, addr, fmt.Sprintf("user%d", i))
		clients = append(clients, c)
	}
	defer func() {
		for _, c := range clients {
			c.close()
		}
	}()

	waitForCondition(t, "10 clients joined", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == maxClients
	})

	// 11th connection must be rejected gracefully and closed.
	extra := dialClient(t, addr)
	defer extra.close()
	_ = extra.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	data, err := io.ReadAll(extra.conn)
	if err != nil {
		t.Fatalf("expected clean close for 11th client, got error: %v", err)
	}
	if !strings.Contains(string(data), "Server is full") {
		t.Fatalf("expected server full message, got: %q", string(data))
	}

	// Once one client disconnects, another client must be able to join.
	clients[0].close()
	waitForCondition(t, "slot freed", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return server.activeConnections == maxClients-1
	})

	replacement := connectAndJoin(t, addr, "replacement")
	defer replacement.close()
	waitForCondition(t, "replacement joined", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == maxClients
	})
}

func TestConcurrentMessaging(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	const numClients = 5
	const msgsPerClient = 5

	clients := make([]*testClient, numClients)
	for i := 0; i < numClients; i++ {
		clients[i] = connectAndJoin(t, addr, fmt.Sprintf("worker%d", i))
		defer clients[i].close()
	}

	waitForCondition(t, "all workers joined", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == numClients
	})

	var wg sync.WaitGroup
	for i := 0; i < numClients; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for m := 0; m < msgsPerClient; m++ {
				clients[idx].sendLine(t, fmt.Sprintf("msg-%d-%d", idx, m))
			}
		}(i)
	}
	wg.Wait()

	waitForCondition(t, "all messages recorded in history", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.history) == numClients*msgsPerClient
	})
}

func TestInvalidCLIArgsBinary(t *testing.T) {
	binaryPath := filepath.Join(t.TempDir(), "TCPChat")
	buildCmd := exec.Command("go", "build", "-o", binaryPath, ".")
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(output))
	}

	invalidCases := [][]string{
		{"abc"},
		{"8080", "9090"},
		{"0"},
	}

	for _, args := range invalidCases {
		cmd := exec.Command(binaryPath, args...)
		output, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected non-zero exit for args %v", args)
		}
		got := strings.TrimSpace(string(output))
		if got != usageMessage {
			t.Fatalf("args %v printed %q, want %q", args, got, usageMessage)
		}
	}
}

func TestEOFBeforeJoiningFreesSlotAndNoLeaveNotice(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	alice := connectAndJoin(t, addr, "alice")
	defer alice.close()
	waitForCondition(t, "alice joined", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return len(server.clients) == 1
	})

	// Connect and disconnect immediately before entering a username.
	ghost := dialClient(t, addr)
	ghost.readUntilPrompt(t, "[ENTER YOUR NAME]: ")
	ghost.close()

	waitForCondition(t, "ghost slot freed", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return server.activeConnections == 1
	})

	// No leave notice should be sent for a client that never joined.
	alice.expectNoMessage(t, 120*time.Millisecond)
}

func TestMaxClientsCountsPendingUsernames(t *testing.T) {
	server, addr, cleanup := startTestServer(t, maxClients)
	defer cleanup()

	pending := make([]*testClient, 0, maxClients)
	for i := 0; i < maxClients; i++ {
		c := dialClient(t, addr)
		c.readUntilPrompt(t, "[ENTER YOUR NAME]: ")
		pending = append(pending, c)
	}
	defer func() {
		for _, c := range pending {
			c.close()
		}
	}()

	waitForCondition(t, "10 pending connections reserved", func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return server.activeConnections == maxClients
	})

	extra := dialClient(t, addr)
	defer extra.close()
	_ = extra.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	data, err := io.ReadAll(extra.conn)
	if err != nil {
		t.Fatalf("expected clean close for 11th client, got error: %v", err)
	}
	if !strings.Contains(string(data), "Server is full") {
		t.Fatalf("expected server full message, got: %q", string(data))
	}
}
