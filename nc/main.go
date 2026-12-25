// Command nc is a small NetCat client: it connects to a server, sends what
// you type and prints what the server answers.
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"os"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Println("[USAGE]: ./nc $host $port")
		os.Exit(1)
	}

	conn, err := net.Dial("tcp", net.JoinHostPort(os.Args[1], os.Args[2]))
	if err != nil {
		log.Fatalf("cannot connect: %v", err)
	}
	defer conn.Close()

	if err := talk(conn, os.Stdin, os.Stdout); err != nil {
		log.Printf("connection lost: %v", err)
	}
}

// talk copies in both directions at once: keyboard to server in a goroutine,
// server to screen here. It returns when the server closes the connection.
func talk(conn net.Conn, keyboard io.Reader, screen io.Writer) error {
	go func() {
		if _, err := io.Copy(conn, keyboard); err != nil {
			return
		}
		// No more input: tell the server, but keep reading its answers.
		if tcp, ok := conn.(*net.TCPConn); ok {
			tcp.CloseWrite()
		}
	}()

	_, err := io.Copy(screen, conn)
	return err
}
