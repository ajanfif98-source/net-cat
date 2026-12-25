package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
)

const (
	defaultPort = "8989"
	usage       = "[USAGE]: ./TCPChat $port"
)

func main() {
	port, err := parsePort(os.Args[1:])
	if err != nil {
		fmt.Println(usage)
		os.Exit(1)
	}

	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("cannot start server: %v", err)
	}
	fmt.Printf("Listening on the port :%s\n", port)

	NewServer().Serve(listener)
}

// parsePort returns the port to listen on: the default when no argument is
// given, or the single argument when it is a number from 1 to 65535.
func parsePort(args []string) (string, error) {
	if len(args) == 0 {
		return defaultPort, nil
	}
	if len(args) > 1 {
		return "", errors.New("too many arguments")
	}

	port := args[0]
	if port == "" || strings.Trim(port, "0123456789") != "" {
		return "", errors.New("port must be a number")
	}
	number, err := net.LookupPort("tcp", port) // also rejects ports above 65535
	if err != nil || number == 0 {
		return "", errors.New("port is out of range")
	}
	return port, nil
}
