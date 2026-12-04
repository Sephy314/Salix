package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	salix "salix/implementation"
)

// SALIX_DOCKER_E2E=1 is set only by compose.e2e.yaml. The test verifies that
// the E2E command submits through a real TCP node and observes application on
// every node via their independent HTTP status endpoints.
func TestDockerComposeE2E(t *testing.T) {
	if os.Getenv("SALIX_DOCKER_E2E") != "1" {
		t.Skip("Docker Compose E2E runs only inside the e2e-test container")
	}
	configPath := os.Getenv("SALIX_E2E_CONFIG")
	if configPath == "" {
		configPath = "/etc/salix/cluster.json"
	}
	clientID := salix.ClientID(os.Getenv("SALIX_E2E_CLIENT_ID"))
	if clientID == "" {
		clientID = "e2e-client"
	}
	keyPath := os.Getenv("SALIX_CLIENT_KEY_FILE")
	if keyPath == "" {
		t.Fatal("SALIX_CLIENT_KEY_FILE is required")
	}
	encodedPrivate, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	privateKeyBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encodedPrivate)))
	if err != nil || len(privateKeyBytes) != ed25519.PrivateKeySize {
		t.Fatal("Docker E2E client private key is missing or malformed")
	}
	config, err := readClusterConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	clientPublicEncoded := config.Clients[clientID]
	clientPublicBytes, err := base64.StdEncoding.DecodeString(clientPublicEncoded)
	if err != nil || !ed25519.PublicKey(clientPublicBytes).Equal(ed25519.PrivateKey(privateKeyBytes).Public().(ed25519.PublicKey)) {
		t.Fatal("Docker E2E client private key does not match configured public key")
	}
	if len(config.Nodes) < 4 || len(config.Nodes) <= 2*config.FaultBound+1 {
		t.Fatalf("expected test cluster satisfying n>2f+1, got n=%d f=%d", len(config.Nodes), config.FaultBound)
	}

	requestID := fmt.Sprintf("docker-e2e-%d", time.Now().UnixNano())
	body := []byte("end-to-end-transfer-payload")
	proposal, err := salix.NewProposal(requestID, clientID, body, ed25519.PrivateKey(privateKeyBytes))
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range config.Nodes {
		waitForHTTP(t, "http://"+string(node.ID)+":8080/healthz")
	}

	transport, err := salix.NewTCPTransport(config.endpoints())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := salix.Propose(ctx, clientID, proposal, config.nodeIDs(), transport); err != nil {
		t.Fatalf("Propose over container network: %v", err)
	}

	for _, node := range config.Nodes {
		statusURL := "http://" + string(node.ID) + ":8080/commits/" + proposal.ProposeID.String()
		waitForCommit(t, statusURL, proposal.ProposeID.String())
	}
}

func waitForHTTP(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		response, err := client.Get(url)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusNoContent {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("node did not become ready: %s", url)
}

func waitForCommit(t *testing.T, url, expectedProposeID string) {
	t.Helper()
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(45 * time.Second)
	var lastStatus int
	var lastError error
	for time.Now().Before(deadline) {
		response, err := client.Get(url)
		if err != nil {
			lastError = err
			time.Sleep(100 * time.Millisecond)
			continue
		}
		lastStatus = response.StatusCode
		if response.StatusCode == http.StatusOK {
			var record commitRecord
			decodeErr := json.NewDecoder(response.Body).Decode(&record)
			_ = response.Body.Close()
			if decodeErr == nil && record.ProposeID == expectedProposeID {
				return
			}
			lastError = decodeErr
		} else {
			_ = response.Body.Close()
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("node did not apply ProposeId %s: url=%s status=%d err=%v", expectedProposeID, url, lastStatus, lastError)
}

func TestNodeStatusEndpointRecordsCommit(t *testing.T) {
	registry := newCommitRegistry()
	server := httptest.NewServer(registry.handler())
	defer server.Close()
	var proposalID salix.ProposeID
	proposalID[0] = 0x42
	cert := salix.CommitCert{Request: salix.Request{
		Proposal: salix.Proposal{ProposeID: proposalID, RequestID: "status-test"},
		Sequence: 4,
	}}
	if err := registry.Apply(context.Background(), cert); err != nil {
		t.Fatal(err)
	}
	response, err := server.Client().Get(server.URL + "/commits/" + proposalID.String())
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want %d", response.StatusCode, http.StatusOK)
	}
	var record commitRecord
	if err := json.NewDecoder(response.Body).Decode(&record); err != nil {
		t.Fatal(err)
	}
	if record.ProposeID != proposalID.String() || record.RequestID != "status-test" || record.Sequence != 4 {
		t.Fatalf("unexpected commit record: %+v", record)
	}
}

func TestClusterConfigRejectsMissingNodePublicKey(t *testing.T) {
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	config := clusterConfig{
		FaultBound: 0,
		Nodes: []nodeConfig{
			{ID: "n0", Address: "n0:9000", PublicKey: "not-base64"},
			{ID: "n1", Address: "n1:9000", PublicKey: base64.StdEncoding.EncodeToString(publicKey)},
		},
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "cluster.json")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readClusterConfig(path); err == nil || !strings.Contains(err.Error(), "public key") {
		t.Fatalf("expected invalid node public key rejection, got %v", err)
	}
}
