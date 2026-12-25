package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
)

// maxWaiting is how many lines may queue up for a client that reads slowly.
const maxWaiting = 1000

// client is one person in the chat.
type client struct {
	name     string
	conn     net.Conn
	outgoing chan string // lines waiting to be written to conn
}

// handle looks after one connection from the welcome text to the goodbye.
func (s *Server) handle(conn net.Conn) {
	defer conn.Close()

	input := bufio.NewScanner(conn)
	name, err := askName(conn, input)
	if err != nil {
		return // left before choosing a name, so nobody needs to be told
	}

	c := &client{name: name, conn: conn, outgoing: make(chan string, maxWaiting)}
	go c.writeLoop()

	s.join <- c
	defer func() { s.leave <- c }()

	for input.Scan() {
		text := strings.TrimSpace(input.Text())
		if text != "" {
			s.messages <- message{from: c, text: text}
		}
	}
	if err := input.Err(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.Printf("reading from %s: %v", c.name, err)
	}
}

// askName shows the welcome text and repeats the question until the answer
// is not empty.
func askName(conn net.Conn, input *bufio.Scanner) (string, error) {
	if _, err := fmt.Fprint(conn, welcome+namePrompt); err != nil {
		return "", err
	}
	for input.Scan() {
		if name := strings.TrimSpace(input.Text()); name != "" {
			return name, nil
		}
		if _, err := fmt.Fprint(conn, namePrompt); err != nil {
			return "", err
		}
	}
	return "", io.EOF
}

// send queues a line for the client and never blocks. A client that has
// stopped reading fills its queue and is disconnected, so it cannot freeze
// the chat for everyone else.
func (c *client) send(line string) {
	select {
	case c.outgoing <- line:
	default:
		c.conn.Close()
	}
}

// writeLoop writes the queued lines to the connection.
func (c *client) writeLoop() {
	for line := range c.outgoing {
		if _, err := fmt.Fprint(c.conn, line); err != nil {
			c.conn.Close() // also ends the read loop in handle
			return
		}
	}
}
