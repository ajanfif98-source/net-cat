package main

import (
	"errors"
	"fmt"
	"log"
	"os"
)

const (
	defaultPort  = "8989"
	maxClients   = 10
	usageMessage = "[USAGE]: ./TCPChat $port"
)

// errInvalidArgs is returned when command-line arguments do not match usage.
var errInvalidArgs = errors.New("invalid arguments")

// parsePort validates the optional port argument and returns the port string.
//
// Responsibility: Enforce zero or one numeric TCP port argument (1-65535).
// Inputs: args - command-line arguments excluding the program name (os.Args[1:]).
// Outputs: validated port string, or errInvalidArgs when input is invalid.
// Called by: main (and unit tests).
func parsePort(args []string) (string, error) {
	if len(args) == 0 {
		return defaultPort, nil
	}

	if len(args) > 1 {
		return "", errInvalidArgs
	}

	port := args[0]
	if len(port) == 0 {
		return "", errInvalidArgs
	}

	// Convert digits manually so we only use allowed standard-library packages.
	portNumber := 0
	for i := 0; i < len(port); i++ {
		ch := port[i]
		if ch < '0' || ch > '9' {
			return "", errInvalidArgs
		}
		portNumber = portNumber*10 + int(ch-'0')
		if portNumber > 65535 {
			return "", errInvalidArgs
		}
	}

	if portNumber < 1 {
		return "", errInvalidArgs
	}

	return port, nil
}

// main is the entry point of the TCPChat server.
//
// Responsibility: Read CLI arguments, create the server, and start listening.
// Called by: Go runtime when the program starts.
func main() {
	port, err := parsePort(os.Args[1:])
	if err != nil {
		fmt.Println(usageMessage)
		os.Exit(1)
	}

	server := NewServer(":"+port, maxClients)
	if err := server.Start(); err != nil {
		log.Printf("Failed to start server: %v", err)
		os.Exit(1)
	}
}
