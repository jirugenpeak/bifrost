package wire

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

const (
	Version   = 1
	heartbeat = 200 * time.Millisecond
	timeout   = time.Second
)

type Kind string

const (
	Hello  Kind = "hello"
	Beat   Kind = "heartbeat"
	Enter  Kind = "enter"
	Move   Kind = "move"
	Button Kind = "button"
	Key    Kind = "key"
	Wheel  Kind = "wheel"
	Leave  Kind = "leave"
)

// Coordinates are zero-based pixels on the Windows primary display.
type Message struct {
	Kind    Kind `json:"kind"`
	Version int  `json:"version,omitempty"`
	Width   int  `json:"width,omitempty"`
	Height  int  `json:"height,omitempty"`
	X       int  `json:"x,omitempty"`
	Y       int  `json:"y,omitempty"`
	Button  int  `json:"button,omitempty"`
	Down    bool `json:"down,omitempty"`
	Steps   int  `json:"steps,omitempty"`
	// Hello advertises keyboard support. Enter opts in for that crossing.
	Keyboard bool   `json:"keyboard,omitempty"`
	Scan     uint16 `json:"scan,omitempty"`
}

type Peer struct {
	net.Conn
	reader *bufio.Reader
	writer *json.Encoder
}

func NewPeer(conn net.Conn) *Peer {
	return &Peer{Conn: conn, reader: bufio.NewReaderSize(conn, 4096), writer: json.NewEncoder(conn)}
}

func (p *Peer) Receive() (Message, error) {
	var message Message
	if err := p.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return message, err
	}
	line, err := p.reader.ReadSlice('\n')
	if err != nil {
		return message, err
	}
	if err := json.Unmarshal(line, &message); err != nil {
		return message, fmt.Errorf("decode message: %w", err)
	}
	return message, nil
}

func (p *Peer) Send(message Message) error {
	if err := p.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	return p.writer.Encode(message)
}

// Run sends heartbeats in both directions. The callback and caller own input
// state. Returning from Run means no further callbacks or writes can occur.
func (p *Peer) Run(ctx context.Context, outbox *Outbox, receive func(Message) error) error {
	ctx, cancel := context.WithCancel(ctx)
	var ready <-chan struct{}
	if outbox != nil {
		ready = outbox.ready
	}
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		defer p.Close()
		ticker := time.NewTicker(heartbeat)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if p.Send(Message{Kind: Beat}) != nil {
					return
				}
			case <-ready:
				if p.Send(outbox.take()) != nil {
					return
				}
			}
		}
	}()
	defer func() {
		cancel()
		p.Close()
		<-writerDone
	}()

	for {
		message, err := p.Receive()
		if err != nil {
			return err
		}
		if message.Kind != Beat {
			if err := receive(message); err != nil {
				return err
			}
		}
	}
}
