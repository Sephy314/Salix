package salix

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

const (
	maxTCPMessageSize = 16 << 20
	maxTCPNodeIDSize  = 1024
	tcpAckOK          = byte(0)
	tcpAckError       = byte(1)
)

// TCPTransport is a small length-prefixed transport for running the prototype
// across processes. It is intended for local deployments and Docker E2E tests;
// it does not authenticate the TCP peer. Production deployments must add
// authenticated transport (for example mutual TLS) before using it on an
// untrusted network.
type TCPTransport struct {
	endpoints map[NodeID]string
	timeout   time.Duration
}

// NewTCPTransport creates a TCP transport. The endpoint map must contain an
// address in host:port form for every node to which messages may be sent.
func NewTCPTransport(endpoints map[NodeID]string) (*TCPTransport, error) {
	if len(endpoints) == 0 {
		return nil, errors.New("TCP transport requires at least one endpoint")
	}
	copyOf := make(map[NodeID]string, len(endpoints))
	for id, address := range endpoints {
		if id == "" {
			return nil, errors.New("TCP transport endpoint has empty node ID")
		}
		if address == "" {
			return nil, fmt.Errorf("TCP transport endpoint for %q is empty", id)
		}
		copyOf[id] = address
	}
	return &TCPTransport{endpoints: copyOf, timeout: 10 * time.Second}, nil
}

// SetTimeout configures connection establishment and response timeouts.
// Configure it before sharing the transport with concurrent senders.
func (transport *TCPTransport) SetTimeout(timeout time.Duration) {
	if transport == nil || timeout <= 0 {
		return
	}
	transport.timeout = timeout
}

func (transport *TCPTransport) Send(ctx context.Context, from, to NodeID, payload []byte) error {
	if transport == nil {
		return errors.New("TCP transport is nil")
	}
	if from == "" || len(from) > maxTCPNodeIDSize {
		return fmt.Errorf("invalid TCP sender ID length: %d", len(from))
	}
	if len(payload) > maxTCPMessageSize {
		return fmt.Errorf("TCP message exceeds %d-byte limit", maxTCPMessageSize)
	}
	address, exists := transport.endpoints[to]
	if !exists {
		return fmt.Errorf("no TCP endpoint configured for node %q", to)
	}

	dialCtx, cancel := context.WithTimeout(ctx, transport.timeout)
	defer cancel()
	connection, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", address)
	if err != nil {
		return fmt.Errorf("dial node %q at %s: %w", to, address, err)
	}
	defer connection.Close()
	if deadline, ok := dialCtx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}

	if err := writeTCPFrame(connection, from, payload); err != nil {
		return fmt.Errorf("send message to node %q: %w", to, err)
	}
	status, remoteErr, err := readTCPAck(connection)
	if err != nil {
		return fmt.Errorf("read acknowledgement from node %q: %w", to, err)
	}
	if status != tcpAckOK {
		return fmt.Errorf("node %q rejected message: %s", to, remoteErr)
	}
	return nil
}

func writeTCPFrame(writer io.Writer, from NodeID, payload []byte) error {
	if from == "" || len(from) > maxTCPNodeIDSize || len(from) > int(^uint16(0)) {
		return errors.New("invalid sender ID length")
	}
	if len(payload) > maxTCPMessageSize {
		return fmt.Errorf("message exceeds %d-byte limit", maxTCPMessageSize)
	}
	var header [6]byte
	binary.BigEndian.PutUint16(header[:2], uint16(len(from)))
	binary.BigEndian.PutUint32(header[2:], uint32(len(payload)))
	if err := writeAll(writer, header[:]); err != nil {
		return err
	}
	if err := writeAll(writer, []byte(from)); err != nil {
		return err
	}
	return writeAll(writer, payload)
}

func writeAll(writer io.Writer, payload []byte) error {
	for len(payload) > 0 {
		written, err := writer.Write(payload)
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
		payload = payload[written:]
	}
	return nil
}

func readTCPFrame(reader io.Reader) (NodeID, []byte, error) {
	var header [6]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return "", nil, err
	}
	fromSize := int(binary.BigEndian.Uint16(header[:2]))
	payloadSize := int(binary.BigEndian.Uint32(header[2:]))
	if fromSize == 0 || fromSize > maxTCPNodeIDSize {
		return "", nil, fmt.Errorf("invalid sender ID length %d", fromSize)
	}
	if payloadSize > maxTCPMessageSize {
		return "", nil, fmt.Errorf("message exceeds %d-byte limit", maxTCPMessageSize)
	}
	from := make([]byte, fromSize)
	if _, err := io.ReadFull(reader, from); err != nil {
		return "", nil, err
	}
	payload := make([]byte, payloadSize)
	if _, err := io.ReadFull(reader, payload); err != nil {
		return "", nil, err
	}
	return NodeID(from), payload, nil
}

func writeTCPAck(writer io.Writer, status byte, message string) error {
	if len(message) > maxTCPMessageSize {
		message = message[:maxTCPMessageSize]
	}
	var header [5]byte
	header[0] = status
	binary.BigEndian.PutUint32(header[1:], uint32(len(message)))
	if err := writeAll(writer, header[:]); err != nil {
		return err
	}
	return writeAll(writer, []byte(message))
}

func readTCPAck(reader io.Reader) (byte, string, error) {
	var header [5]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return 0, "", err
	}
	messageSize := int(binary.BigEndian.Uint32(header[1:]))
	if messageSize > maxTCPMessageSize {
		return 0, "", fmt.Errorf("acknowledgement exceeds %d-byte limit", maxTCPMessageSize)
	}
	message := make([]byte, messageSize)
	if _, err := io.ReadFull(reader, message); err != nil {
		return 0, "", err
	}
	return header[0], string(message), nil
}

// ServeTCP serves protocol frames from listener until ctx is cancelled. Each
// connection is handled independently so nested Type1/Type2 dissemination does
// not block delivery to unrelated consensus instances.
func ServeTCP(ctx context.Context, listener net.Listener, node *Node) error {
	if listener == nil || node == nil {
		return errors.New("TCP server requires a listener and node")
	}
	closed := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = listener.Close()
		case <-closed:
		}
	}()
	defer close(closed)

	var handlers sync.WaitGroup
	defer handlers.Wait()
	for {
		connection, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return fmt.Errorf("accept TCP connection: %w", err)
		}
		handlers.Add(1)
		go func(connection net.Conn) {
			defer handlers.Done()
			serveTCPConnection(ctx, connection, node)
		}(connection)
	}
}

func serveTCPConnection(ctx context.Context, connection net.Conn, node *Node) {
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(30 * time.Second))
	from, payload, err := readTCPFrame(connection)
	if err == nil {
		err = node.Handle(ctx, from, payload)
	}
	if err != nil {
		_ = writeTCPAck(connection, tcpAckError, err.Error())
		return
	}
	_ = writeTCPAck(connection, tcpAckOK, "")
}
