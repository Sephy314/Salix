package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	salix "salix/implementation"
)

func runNode(args []string) error {
	flags := flagSet("node")
	configPath := flags.String("config", "/etc/salix/cluster.json", "cluster configuration file")
	id := flags.String("id", "", "local node ID")
	listen := flags.String("listen", ":9000", "TCP listen address")
	keyPath := flags.String("key", "", "node private key file (base64 Ed25519)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *id == "" {
		return errors.New("node ID is required")
	}
	config, err := readClusterConfig(*configPath)
	if err != nil {
		return err
	}
	var local *nodeConfig
	for i := range config.Nodes {
		if config.Nodes[i].ID == salix.NodeID(*id) {
			local = &config.Nodes[i]
			break
		}
	}
	if local == nil {
		return fmt.Errorf("node %q does not exist in cluster config", *id)
	}
	if *keyPath == "" {
		return errors.New("node private key file is required")
	}
	encodedPrivate, err := os.ReadFile(*keyPath)
	if err != nil {
		return fmt.Errorf("read node private key: %w", err)
	}
	privateBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encodedPrivate)))
	if err != nil || len(privateBytes) != ed25519.PrivateKeySize {
		return errors.New("node private key file is not a valid base64 Ed25519 key")
	}
	privateKey := ed25519.PrivateKey(privateBytes)
	nodePublicKeys, err := config.nodePublicKeys()
	if err != nil {
		return err
	}
	clientPublicKeys, err := config.clientPublicKeys()
	if err != nil {
		return err
	}
	transport, err := salix.NewTCPTransport(config.endpoints())
	if err != nil {
		return err
	}
	transport.SetTimeout(10 * time.Second)
	registry := newCommitRegistry()
	var outputMu sync.Mutex
	node, err := salix.NewNode(salix.NodeConfig{
		ID:               salix.NodeID(*id),
		Nodes:            config.nodeIDs(),
		FaultBound:       config.FaultBound,
		PrivateKey:       privateKey,
		NodePublicKeys:   nodePublicKeys,
		ClientPublicKeys: clientPublicKeys,
		Transport:        transport,
		StateMachine:     registry,
		ClientNotifier: salix.ClientNotifierFunc(func(_ context.Context, _ salix.ClientID, cert salix.CommitCert) error {
			outputMu.Lock()
			defer outputMu.Unlock()
			fmt.Printf("COMMITTED node=%s sequence=%d propose_id=%s request_id=%s\n", *id, cert.Request.Sequence, cert.Request.Proposal.ProposeID, cert.Request.Proposal.RequestID)
			return nil
		}),
	})
	if err != nil {
		return err
	}
	statusAddress := os.Getenv("SALIX_STATUS_ADDR")
	if statusAddress != "" {
		statusServer := &http.Server{Addr: statusAddress, Handler: registry.handler(), ReadHeaderTimeout: 2 * time.Second}
		go func() {
			if serveErr := statusServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				fmt.Fprintln(os.Stderr, "status server:", serveErr)
			}
		}()
		defer func() {
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Second)
			defer shutdownCancel()
			_ = statusServer.Shutdown(shutdownCtx)
		}()
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	fmt.Printf("READY node=%s address=%s f=%d\n", *id, listener.Addr(), config.FaultBound)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return salix.ServeTCP(ctx, listener, node)
}

func runHealthcheck(args []string) error {
	flags := flagSet("healthcheck")
	address := flags.String("address", "127.0.0.1:9000", "node listen address")
	if err := flags.Parse(args); err != nil {
		return err
	}
	connection, err := net.DialTimeout("tcp", *address, 300*time.Millisecond)
	if err != nil {
		return err
	}
	_ = connection.Close()
	return nil
}

func runStatus(args []string) error {
	flags := flagSet("status")
	configPath := flags.String("config", "/etc/salix/cluster.json", "cluster configuration file")
	proposeID := flags.String("propose-id", "", "ProposeId to query")
	statusURL := flags.String("status-url", "http://{node}:8080", "node status URL template")
	timeout := flags.Duration("timeout", 45*time.Second, "polling deadline")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *proposeID == "" {
		return errors.New("ProposeId is required")
	}
	config, err := readClusterConfig(*configPath)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	for {
		allCommitted := true
		for _, node := range config.Nodes {
			url := strings.ReplaceAll(*statusURL, "{node}", string(node.ID))
			response, requestErr := client.Get(strings.TrimRight(url, "/") + "/commits/" + *proposeID)
			if requestErr != nil {
				allCommitted = false
				break
			}
			var record commitRecord
			decodeErr := json.NewDecoder(response.Body).Decode(&record)
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK || decodeErr != nil || record.ProposeID != *proposeID {
				allCommitted = false
				break
			}
		}
		if allCommitted {
			fmt.Printf("E2E_COMMITTED propose_id=%s nodes=%d\n", *proposeID, len(config.Nodes))
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for all nodes to commit %s: %w", *proposeID, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func clientTransport(config clusterConfig, timeout time.Duration) (*salix.TCPTransport, error) {
	transport, err := salix.NewTCPTransport(config.endpoints())
	if err != nil {
		return nil, err
	}
	transport.SetTimeout(timeout)
	return transport, nil
}

func runE2E(args []string) error {
	flags := flagSet("e2e")
	configPath := flags.String("config", "/etc/salix/cluster.json", "cluster configuration file")
	clientIDValue := flags.String("client", "e2e-client", "registered client ID")
	requestID := flags.String("request-id", "docker-e2e-request", "request ID")
	bodyValue := flags.String("body", "docker-e2e-payload", "request body")
	statusURL := flags.String("status-url", "", "status URL template, e.g. http://{node}:8080")
	timeout := flags.Duration("timeout", 45*time.Second, "E2E deadline")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *clientIDValue == "" || *requestID == "" || *timeout <= 0 {
		return errors.New("client, request ID, and positive timeout are required")
	}
	config, err := readClusterConfig(*configPath)
	if err != nil {
		return err
	}
	clientID := salix.ClientID(*clientIDValue)
	encodedClientKey, exists := config.Clients[clientID]
	if !exists {
		return fmt.Errorf("client %q has no configured public key", clientID)
	}
	clientKeyPath := os.Getenv("SALIX_CLIENT_KEY_FILE")
	if clientKeyPath == "" {
		return errors.New("SALIX_CLIENT_KEY_FILE must point to the test client key file")
	}
	clientPrivateBytes, err := os.ReadFile(clientKeyPath)
	if err != nil {
		return fmt.Errorf("read test client private key: %w", err)
	}
	clientPrivateEncoded := strings.TrimSpace(string(clientPrivateBytes))
	if clientPrivateEncoded == "" {
		return errors.New("test client key file is empty")
	}
	clientPrivate, err := base64.StdEncoding.DecodeString(clientPrivateEncoded)
	if err != nil || len(clientPrivate) != ed25519.PrivateKeySize {
		return errors.New("test client key file is not a valid base64 Ed25519 private key")
	}
	clientPublicBytes, err := base64.StdEncoding.DecodeString(encodedClientKey)
	if err != nil || !ed25519.PublicKey(clientPublicBytes).Equal(ed25519.PrivateKey(clientPrivate).Public().(ed25519.PublicKey)) {
		return errors.New("client private key does not match the cluster public key")
	}
	proposal, err := salix.NewProposal(*requestID, clientID, []byte(*bodyValue), ed25519.PrivateKey(clientPrivate))
	if err != nil {
		return err
	}
	transport, err := clientTransport(config, *timeout)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if err := salix.Propose(ctx, clientID, proposal, config.nodeIDs(), transport); err != nil {
		return fmt.Errorf("Propose: %w", err)
	}
	fmt.Printf("PROPOSED propose_id=%s request_id=%s\n", proposal.ProposeID, proposal.RequestID)
	if *statusURL == "" {
		return nil
	}
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		allCommitted := true
		for _, node := range config.Nodes {
			url := strings.ReplaceAll(strings.TrimRight(*statusURL, "/"), "{node}", string(node.ID))
			requestURL := url + "/commits/" + proposal.ProposeID.String()
			response, requestErr := client.Get(requestURL)
			if requestErr != nil {
				allCommitted = false
				break
			}
			var record commitRecord
			decodeErr := json.NewDecoder(response.Body).Decode(&record)
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK || decodeErr != nil || record.ProposeID != proposal.ProposeID.String() {
				allCommitted = false
				break
			}
		}
		if allCommitted {
			fmt.Printf("E2E_COMMITTED propose_id=%s nodes=%d\n", proposal.ProposeID, len(config.Nodes))
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for all %d nodes to commit ProposeId %s: %w", len(config.Nodes), proposal.ProposeID, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
