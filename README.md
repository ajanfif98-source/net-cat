# Net-Cat: TCP group chat

A chat server written in Go. People connect over TCP, choose a name and talk
in one shared room.

## Run it

Start the server:

    go run .            # Listening on the port :8989
    go run . 2525       # Listening on the port :2525

Connect, each person in a separate terminal:

    nc localhost 2525             # Linux and macOS
    go run ./nc localhost 2525    # any system, including Windows

To leave the chat press Ctrl+C.

## How it works

Each connection has two goroutines, one reading and one writing. They never
touch shared data. They send events (join, message, leave) through channels to
a single goroutine, `run` in `server.go`, which owns the client list and the
history and handles one event at a time.

    client goroutines --join / messages / leave--> run --outgoing--> clients

| File         | What it does                                          |
|--------------|-------------------------------------------------------|
| `main.go`    | reads the port, starts listening                      |
| `server.go`  | accepts up to 10 connections, runs the chat room      |
| `client.go`  | asks for the name, reads and writes for one person    |
| `message.go` | welcome text and message format                       |
| `nc/main.go` | a small client that works like `nc $host $port`       |

## Test it

    go test ./...
