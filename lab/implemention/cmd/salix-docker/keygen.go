package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"

	salix "salix/implementation"
)

func runKeygen(args []string) error {
	flags := flagSet("keygen")
	count := flags.Int("nodes", 4, "number of nodes (minimum n > 2f+1)")
	faultBound := flags.Int("f", 1, "Byzantine fault bound")
	clientID := flags.String("client", "e2e-client", "client identifier")
	output := flags.String("out", "cluster.json", "output cluster configuration path")
	secretsDirectory := flags.String("secrets-dir", "cluster.secrets", "directory with per-node and client private-key output paths")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *faultBound < 0 || *count <= 2**faultBound+1 {
		return fmt.Errorf("node count %d must satisfy n > 2f+1 for f=%d", *count, *faultBound)
	}
	if *clientID == "" {
		return fmt.Errorf("client ID must not be empty")
	}
	config := clusterConfig{FaultBound: *faultBound, Clients: make(map[salix.ClientID]string)}
	if err := os.MkdirAll(*secretsDirectory, 0o755); err != nil {
		return err
	}
	for i := 0; i < *count; i++ {
		publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		id := salix.NodeID(fmt.Sprintf("node-%d", i))
		config.Nodes = append(config.Nodes, nodeConfig{
			ID:        id,
			Address:   fmt.Sprintf("node-%d:9000", i),
			PublicKey: base64.StdEncoding.EncodeToString(publicKey),
		})
		nodeSecretDirectory := fmt.Sprintf("%s/node-%d", *secretsDirectory, i)
		if err := os.MkdirAll(nodeSecretDirectory, 0o755); err != nil {
			return err
		}
		privateKeyPath := nodeSecretDirectory + "/node.key"
		if err := os.WriteFile(privateKeyPath, []byte(base64.StdEncoding.EncodeToString(privateKey)), 0o444); err != nil {
			return err
		}
	}
	clientPublic, clientPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	config.Clients[salix.ClientID(*clientID)] = base64.StdEncoding.EncodeToString(clientPublic)
	clientSecretDirectory := *secretsDirectory + "/client"
	if err := os.MkdirAll(clientSecretDirectory, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(clientSecretDirectory+"/client.key", []byte(base64.StdEncoding.EncodeToString(clientPrivate)), 0o444); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*output, payload, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %d-node public configuration to %s (f=%d)\n", *count, *output, *faultBound)
	fmt.Printf("wrote isolated per-node/client test key volumes under %s (read-only files)\n", *secretsDirectory)
	return nil
}
