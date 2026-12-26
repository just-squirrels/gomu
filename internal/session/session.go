package session

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"

	"gomu/internal/config"
)

type EventKind int

const (
	DataEvent EventKind = iota
	DisconnectedEvent
)

type Event struct {
	Kind EventKind
	Data []byte
	Err  error
}

type Session struct {
	conn      net.Conn
	events    chan Event
	done      chan struct{}
	closeOnce sync.Once
	writeMu   sync.Mutex
}

func Dial(ctx context.Context, world config.World) (*Session, error) {
	address := world.Address()
	dialer := net.Dialer{}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", address, err)
	}
	if world.SSL {
		serverName, _, err := net.SplitHostPort(address)
		if err != nil {
			_ = connection.Close()
			return nil, fmt.Errorf("parse host %s: %w", address, err)
		}
		tlsConnection := tls.Client(connection, &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: serverName,
		})
		if err := tlsConnection.HandshakeContext(ctx); err != nil {
			_ = connection.Close()
			return nil, fmt.Errorf("TLS handshake with %s: %w", address, err)
		}
		connection = tlsConnection
	}

	session := &Session{
		conn:   connection,
		events: make(chan Event, 32),
		done:   make(chan struct{}),
	}
	go session.readLoop()
	return session, nil
}

func (s *Session) Events() <-chan Event {
	return s.events
}

func (s *Session) Send(line string) error {
	line = strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(line)
	return s.write([]byte(line + "\r\n"))
}

func (s *Session) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		_ = s.conn.Close()
	})
}

func (s *Session) write(data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	select {
	case <-s.done:
		return errors.New("connection is closed")
	default:
	}
	if _, err := s.conn.Write(data); err != nil {
		return fmt.Errorf("write to server: %w", err)
	}
	return nil
}

func (s *Session) readLoop() {
	defer close(s.events)
	defer s.Close()

	parser := telnetParser{write: s.write}
	buffer := make([]byte, 32*1024)
	for {
		count, err := s.conn.Read(buffer)
		if count > 0 {
			data := parser.feed(buffer[:count])
			if len(data) > 0 {
				select {
				case s.events <- Event{Kind: DataEvent, Data: data}:
				case <-s.done:
					return
				}
			}
		}
		if err != nil {
			select {
			case <-s.done:
				return
			default:
			}
			event := Event{Kind: DisconnectedEvent}
			if !errors.Is(err, net.ErrClosed) {
				event.Err = err
			}
			select {
			case s.events <- event:
			case <-s.done:
			}
			return
		}
	}
}

const (
	telnetSE   = 240
	telnetGA   = 249
	telnetSB   = 250
	telnetWILL = 251
	telnetWONT = 252
	telnetDO   = 253
	telnetDONT = 254
	telnetIAC  = 255
)

type telnetState int

const (
	telnetData telnetState = iota
	telnetCommand
	telnetOption
	telnetSubnegotiation
	telnetSubnegotiationIAC
)

type telnetParser struct {
	state   telnetState
	command byte
	write   func([]byte) error
}

func (p *telnetParser) feed(input []byte) []byte {
	output := make([]byte, 0, len(input))
	for _, value := range input {
		switch p.state {
		case telnetData:
			if value == telnetIAC {
				p.state = telnetCommand
			} else {
				output = append(output, value)
			}
		case telnetCommand:
			switch value {
			case telnetIAC:
				output = append(output, value)
				p.state = telnetData
			case telnetWILL, telnetWONT, telnetDO, telnetDONT:
				p.command = value
				p.state = telnetOption
			case telnetSB:
				p.state = telnetSubnegotiation
			case telnetGA:
				p.state = telnetData
			default:
				p.state = telnetData
			}
		case telnetOption:
			switch p.command {
			case telnetWILL:
				_ = p.write([]byte{telnetIAC, telnetDONT, value})
			case telnetDO:
				_ = p.write([]byte{telnetIAC, telnetWONT, value})
			}
			p.state = telnetData
		case telnetSubnegotiation:
			if value == telnetIAC {
				p.state = telnetSubnegotiationIAC
			}
		case telnetSubnegotiationIAC:
			switch value {
			case telnetSE:
				p.state = telnetData
			case telnetIAC:
				p.state = telnetSubnegotiation
			default:
				p.state = telnetSubnegotiation
			}
		}
	}
	return output
}
