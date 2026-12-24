package main

import (
	"fmt"
	"log"
	"net"
	"sync"
)

// Server holds all shared state for the TCPChat application.
//
// Fields:
//   - address: TCP host:port address to listen on (for example, ":8989").
//   - maxClients: maximum number of simultaneous connected clients (10).
//   - listener: underlying TCP listener created by net.Listen.
//   - mu: mutex protecting shared fields below (clients, activeConnections, history).
//   - clients: active clients who have entered a valid username, keyed by net.Conn.
//   - activeConnections: total accepted TCP connections, including users still typing a name.
//   - history: formatted chat messages sent since the server started.
type Server struct {
	address    string
	maxClients int
	listener   net.Listener

	mu                sync.Mutex
	clients           map[net.Conn]*Client
	activeConnections int
	history           []string
}

// NewServer creates and initializes a new Server instance.
//
// Responsibility: Build a Server with an empty client map and history slice.
// Inputs: address - TCP address string; maxClients - maximum allowed connections.
// Outputs: pointer to the initialized Server (*Server is used so all goroutines share one instance).
// Called by: main (and tests).
func NewServer(address string, maxClients int) *Server {
	return &Server{
		address:    address,
		maxClients: maxClients,
		clients:    make(map[net.Conn]*Client),
		history:    make([]string, 0),
	}
}

// Start opens the TCP listener and begins accepting incoming connections.
//
// Responsibility: Listen on s.address and run the accept loop until the listener closes.
// Inputs: none (uses s.address).
// Outputs: error if binding the port fails or if accepting hits a fatal error.
// Called by: main (and tests via AcceptLoop after binding a listener).
func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.address, err)
	}

	s.mu.Lock()
	s.listener = listener
	s.mu.Unlock()

	log.Printf("Listening on the port %s", s.address)
	return s.acceptLoop(listener)
}

// acceptLoop waits for new TCP clients and handles each one in its own goroutine.
//
// Responsibility: Repeatedly call listener.Accept() and spawn goroutines for clients.
// Inputs: listener - an open net.Listener.
// Outputs: error if the listener is closed or encounters a fatal error.
// Called by: Start (and tests).
func (s *Server) acceptLoop(listener net.Listener) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("Error accepting connection: %v", err)
			return err
		}

		if !s.reserveConnection() {
			log.Printf("Rejected connection from %s: server is full", conn.RemoteAddr())
			go func(c net.Conn) {
				defer c.Close()
				if _, writeErr := fmt.Fprint(c, serverFullMsg); writeErr != nil {
					log.Printf("Error sending full message to %s: %v", c.RemoteAddr(), writeErr)
				}
			}(conn)
			continue
		}

		go s.handleConnection(conn)
	}
}

// reserveConnection attempts to claim one of the server's maxClients slots.
//
// Responsibility: Atomically check and increment activeConnections.
// Inputs: none.
// Outputs: true if a slot was reserved, false if the server is already full.
// Called by: acceptLoop.
func (s *Server) reserveConnection() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.activeConnections >= s.maxClients {
		return false
	}

	s.activeConnections++
	return true
}

// releaseConnection frees a connection slot reserved by reserveConnection.
//
// Responsibility: Atomically decrement activeConnections when a connection closes.
// Inputs: none.
// Outputs: none.
// Called by: handleConnection (via defer).
func (s *Server) releaseConnection() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.activeConnections > 0 {
		s.activeConnections--
	}
}

// addClient registers a joined client and returns a snapshot of chat history.
//
// Responsibility: Atomically add the client to s.clients and copy s.history
// so the caller can send past messages without holding s.mu during network I/O.
// Inputs: client - pointer to the joined Client.
// Outputs: copy of previous formatted chat messages.
// Called by: handleConnection.
func (s *Server) addClient(client *Client) []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	historyCopy := make([]string, len(s.history))
	copy(historyCopy, s.history)

	s.clients[client.conn] = client
	return historyCopy
}

// removeClient unregisters a client when they disconnect.
//
// Responsibility: Delete the client from s.clients safely under s.mu.
// Inputs: client - pointer to the disconnecting Client.
// Outputs: none.
// Called by: handleConnection (via defer).
func (s *Server) removeClient(client *Client) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.clients, client.conn)
	log.Printf("Client %q disconnected from %s", client.name, client.conn.RemoteAddr())
}

// broadcastChat saves a chat message to history and sends it to all other clients.
//
// Responsibility: Append the message to s.history and snapshot recipients under
// the same lock so history and delivery stay consistent.
// Inputs: sender - author of the message; formatted - line without '\n'.
// Outputs: none (write errors are logged per recipient without disconnecting others).
// Called by: Client.readMessages.
func (s *Server) broadcastChat(sender *Client, formatted string) {
	s.mu.Lock()
	s.history = append(s.history, formatted)
	recipients := s.copyRecipientsLocked(sender)
	s.mu.Unlock()

	s.sendToRecipients(recipients, formatted)
}

// broadcast sends a formatted notification to every connected client except sender.
//
// Responsibility: Copy recipient pointers while locked, release s.mu, then write
// to each recipient so slow connections do not block server state changes.
// Inputs: sender - client to exclude (nil sends to everyone); formatted - line without '\n'.
// Outputs: none (write errors are logged per recipient without disconnecting others).
// Called by: Server.handleConnection (for join and leave notifications).
func (s *Server) broadcast(sender *Client, formatted string) {
	s.mu.Lock()
	recipients := s.copyRecipientsLocked(sender)
	s.mu.Unlock()

	s.sendToRecipients(recipients, formatted)
}

// copyRecipientsLocked returns a snapshot slice of all clients except sender.
//
// Responsibility: Build a safe copy of recipients while the caller holds s.mu.
// Inputs: sender - client to exclude from the snapshot (may be nil).
// Outputs: slice of pointers to recipient Clients.
// Called by: broadcastChat and broadcast (both already hold s.mu).
func (s *Server) copyRecipientsLocked(sender *Client) []*Client {
	recipients := make([]*Client, 0, len(s.clients))
	for _, client := range s.clients {
		if sender != nil && client.conn == sender.conn {
			continue
		}
		recipients = append(recipients, client)
	}
	return recipients
}

// sendToRecipients writes a single formatted line to every client in recipients.
//
// Responsibility: Perform network writes outside s.mu so one slow client does not
// block other clients. A write failure is logged without disconnecting other clients.
// Inputs: recipients - snapshot of target clients; formatted - line without '\n'.
// Outputs: none.
// Called by: broadcastChat and broadcast.
func (s *Server) sendToRecipients(recipients []*Client, formatted string) {
	line := formatted + "\n"
	for _, recipient := range recipients {
		if err := recipient.Send(line); err != nil {
			log.Printf("Error sending message to %q: %v", recipient.name, err)
		}
	}
}
