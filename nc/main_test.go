package main

import (
	"io"
	"net"
	"strings"
	"testing"
)

func TestTalkSendsAndReceives(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	received := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		data, _ := io.ReadAll(conn)
		received <- string(data)
		io.WriteString(conn, "welcome\n")
	}()

	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var screen strings.Builder
	if err := talk(conn, strings.NewReader("hello\n"), &screen); err != nil {
		t.Fatal(err)
	}
	if got := <-received; got != "hello\n" {
		t.Errorf("server received %q", got)
	}
	if screen.String() != "welcome\n" {
		t.Errorf("screen shows %q", screen.String())
	}
}
