package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
)

const welcomeBanner = `Welcome to TCP-Chat!
         _nnnn_
        dGGGGMMb
       @p~qp~~qMb
       M|@||@) M|
       @,----.JM|
      JS^\__/  qKL
     dZP        qKRb
    dZP          qKKb
   fZP            SMb
   HZM            MMMM
   FqM            MMMM
 __| ".        |\dS"qML
 |    ` + "`" + `.       | ` + "`" + `' \Zq
_)      \.___.,|     .'
\____   )MMMMMP|   .'
     ` + "`" + `-'       ` + "`" + `--'
[ENTER YOUR NAME]: `

const (
	emptyNameMessage = "Name cannot be empty.\n[ENTER YOUR NAME]: "
	serverFullMsg    = "Server is full. Maximum of 10 clients reached. Please try again later.\n"
)

// Client represents a single connected TCP chat user.
//
// Fields:
//   - conn: TCP network connection to this client.
//   - name: validated non-empty username chosen by the client.
//   - writeMu: mutex ensuring only one goroutine writes to conn at a time.
type Client struct {
	conn    net.Conn
	name    string
	writeMu sync.Mutex
}

// NewClient wraps a TCP connection and username into a Client struct.
//
// Responsibility: Create a Client instance for a newly joined user.
// Inputs: conn - client's TCP connection; name - non-empty username.
// Outputs: pointer to the new Client.
// Called by: Server.handleConnection.
func NewClient(conn net.Conn, name string) *Client {
	return &Client{
		conn: conn,
		name: name,
	}
}

// Send writes a text string safely to the client's TCP connection.
//
// Responsibility: Prevent concurrent writes to the same net.Conn using writeMu.
// Inputs: message - exact string to write (caller includes '\n' when needed).
// Outputs: error if writing to the socket fails.
// Called by: Server.handleConnection, Server.broadcast, and readUsername.
func (c *Client) Send(message string) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	_, err := fmt.Fprint(c.conn, message)
	return err
}

// readUsername prompts the client until a non-empty username is entered.
//
// Responsibility: Loop until the user provides a non-empty name or disconnects.
// Inputs: reader - buffered reader wrapping the client's TCP connection.
// Outputs: trimmed non-empty username, or an error if reading/writing fails.
// Called by: Server.handleConnection.
func (c *Client) readUsername(reader *bufio.Reader) (string, error) {
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				return "", err
			}
			return "", fmt.Errorf("read username: %w", err)
		}

		name := strings.TrimSpace(line)
		if name == "" {
			if sendErr := c.Send(emptyNameMessage); sendErr != nil {
				return "", fmt.Errorf("send empty name prompt: %w", sendErr)
			}
			continue
		}

		return name, nil
	}
}

// handleConnection runs the full lifecycle of one client inside its own goroutine.
//
// Responsibility:
//  1. Guarantee connection cleanup and slot release on exit (via defer).
//  2. Send the welcome banner and Linux logo.
//  3. Ask for and validate a non-empty username.
//  4. Register the client in the server.
//  5. Keep reading messages until the client disconnects.
//  6. Remove the client on exit.
//
// Inputs: conn - accepted TCP connection.
// Outputs: none (errors are logged; one client error never stops the server).
// Called by: Server.acceptLoop (as a goroutine).
func (s *Server) handleConnection(conn net.Conn) {
	defer func() {
		s.releaseConnection()
		if err := conn.Close(); err != nil {
			log.Printf("Error closing connection %s: %v", conn.RemoteAddr(), err)
		}
	}()

	// Temporary client used before we know the user's name so writes use writeMu.
	client := NewClient(conn, "")

	if err := client.Send(welcomeBanner); err != nil {
		log.Printf("Error sending welcome banner to %s: %v", conn.RemoteAddr(), err)
		return
	}

	reader := bufio.NewReader(conn)
	name, err := client.readUsername(reader)
	if err != nil {
		if err != io.EOF {
			log.Printf("Error getting username from %s: %v", conn.RemoteAddr(), err)
		}
		return
	}

	client.name = name

	// Hold writeMu while registering and sending history so concurrent live
	// messages cannot be written ahead of earlier chat history.
	// Lock order is always client.writeMu -> s.mu here, while broadcasts
	// unlock s.mu before acquiring recipient.writeMu, so deadlock cannot occur.
	client.writeMu.Lock()
	history := s.addClient(client)
	joined := false
	defer func() {
		s.removeClient(client)
		if joined {
			log.Printf("Client %q disconnected from %s", client.name, conn.RemoteAddr())
			leaveMsg := NewSystemMessage(fmt.Sprintf("%s has left our chat.", client.name))
			s.broadcast(client, leaveMsg.Format())
		}
	}()

	var historyErr error
	if len(history) > 0 {
		historyText := strings.Join(history, "\n") + "\n"
		_, historyErr = fmt.Fprint(client.conn, historyText)
	}
	client.writeMu.Unlock()

	if historyErr != nil {
		log.Printf("Error sending chat history to %q: %v", client.name, historyErr)
		return
	}

	joined = true
	log.Printf("Client %q connected from %s", client.name, conn.RemoteAddr())

	joinMsg := NewSystemMessage(fmt.Sprintf("%s has joined our chat.", client.name))
	s.broadcast(client, joinMsg.Format())

	client.readMessages(s, reader)
}

// readMessages reads lines from the client and broadcasts non-empty chat messages.
//
// Responsibility: Continuously read client input, skip empty lines, format messages,
// save them to history, and forward them to all other clients until disconnect.
// Inputs: server - shared Server instance; reader - buffered reader for this client.
// Outputs: none (returns when connection closes or hits a read error).
// Called by: Server.handleConnection.
func (c *Client) readMessages(server *Server, reader *bufio.Reader) {
	for {
		line, err := reader.ReadString('\n')
		text := strings.TrimSpace(line)

		if text != "" {
			msg := NewChatMessage(c.name, text)
			server.broadcastChat(c, msg.Format())
		}

		if err != nil {
			if err != io.EOF {
				log.Printf("Error reading from %q: %v", c.name, err)
			}
			return
		}
	}
}
