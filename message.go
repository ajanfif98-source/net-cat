package main

import (
	"fmt"
	"time"
)

const (
	timestampLayout = "2006-01-02 15:04:05"
	systemSender    = "System"
)

// Message represents a single chat message or system notification.
//
// Fields:
//   - Timestamp: exact time the message was created.
//   - Sender: username of the author, or "System" for join/leave notices.
//   - Text: message body.
type Message struct {
	Timestamp time.Time
	Sender    string
	Text      string
}

// NewChatMessage creates a timestamped chat message from a user.
//
// Responsibility: Build a Message struct for normal client chat text.
// Inputs: sender - username; text - non-empty trimmed message text.
// Outputs: Message value stamped with time.Now().
// Called by: Client.readMessages (and tests).
func NewChatMessage(sender, text string) Message {
	return Message{
		Timestamp: time.Now(),
		Sender:    sender,
		Text:      text,
	}
}

// NewSystemMessage creates a timestamped notification from System.
//
// Responsibility: Build a Message struct for join and leave events.
// Inputs: text - notification text (for example, "alice has joined our chat.").
// Outputs: Message value with Sender set to "System".
// Called by: Server.handleConnection (and tests).
func NewSystemMessage(text string) Message {
	return Message{
		Timestamp: time.Now(),
		Sender:    systemSender,
		Text:      text,
	}
}

// Format converts a Message into the required display format.
//
// Responsibility: Produce "[YYYY-MM-DD HH:MM:SS][sender]: text".
// Inputs: none (reads fields from Message).
// Outputs: formatted message string (without trailing newline).
// Called by: Client.readMessages, Server.handleConnection (and tests).
func (m Message) Format() string {
	return fmt.Sprintf("[%s][%s]: %s", m.Timestamp.Format(timestampLayout), m.Sender, m.Text)
}
