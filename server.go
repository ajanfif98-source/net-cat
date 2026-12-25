package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"time"
)

const maxConnections = 10

// message is a line of text typed by a client.
type message struct {
	from *client
	text string
}

// Server is the chat room. Client goroutines never touch the room's data.
// They send events on these channels, and the run goroutine handles them
// one at a time.
type Server struct {
	join     chan *client
	leave    chan *client
	messages chan message
	slots    chan struct{} // holds one item per open connection
}

// NewServer creates an empty chat room.
func NewServer() *Server {
	return &Server{
		join:     make(chan *client),
		leave:    make(chan *client),
		messages: make(chan message),
		slots:    make(chan struct{}, maxConnections),
	}
}

// Serve accepts connections until the listener is closed.
func (s *Server) Serve(listener net.Listener) {
	go s.run()

	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			log.Printf("accept: %v", err)
			time.Sleep(100 * time.Millisecond) // do not spin if the error repeats
			continue
		}

		select {
		case s.slots <- struct{}{}: // a slot is free: take it
			go func() {
				s.handle(conn)
				<-s.slots // give the slot back
			}()
		default: // all slots are taken
			fmt.Fprintln(conn, "The chat is full, please try again later.")
			conn.Close()
		}
	}
}

// run is the only goroutine that uses the client list and the history,
// so neither of them needs a mutex.
func (s *Server) run() {
	clients := make(map[*client]bool)
	var history []string

	// broadcast sends a line to everyone except one client.
	broadcast := func(line string, except *client) {
		for c := range clients {
			if c != except {
				c.send(line)
			}
		}
	}

	for {
		select {
		case c := <-s.join:
			if len(history) > 0 {
				c.send(strings.Join(history, ""))
			}
			clients[c] = true
			broadcast(formatMessage(time.Now(), systemName, c.name+" has joined our chat."), c)

		case c := <-s.leave:
			delete(clients, c)
			close(c.outgoing) // stops the client's writeLoop
			broadcast(formatMessage(time.Now(), systemName, c.name+" has left our chat."), c)

		case m := <-s.messages:
			line := formatMessage(time.Now(), m.from.name, m.text)
			history = append(history, line)
			broadcast(line, m.from)
		}
	}
}
