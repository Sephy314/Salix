package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"

	salix "salix/implementation"
)

type clusterConfig struct {
	FaultBound int                       `json:"fault_bound"`
	Nodes      []nodeConfig              `json:"nodes"`
	Clients    map[salix.ClientID]string `json:"clients"`
}

type nodeConfig struct {
	ID        salix.NodeID `json:"id"`
	Address   string       `json:"address"`
	PublicKey string       `json:"public_key"`
}

func readClusterConfig(path string) (clusterConfig, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return clusterConfig{}, err
	}
	var config clusterConfig
	if err := json.Unmarshal(payload, &config); err != nil {
		return clusterConfig{}, fmt.Errorf("decode cluster config: %w", err)
	}
	if config.FaultBound < 0 || len(config.Nodes) <= 2*config.FaultBound+1 {
		return clusterConfig{}, fmt.Errorf("node count %d must satisfy n > 2f+1 for f=%d", len(config.Nodes), config.FaultBound)
	}
	seen := make(map[salix.NodeID]struct{}, len(config.Nodes))
	for _, node := range config.Nodes {
		if node.ID == "" || node.Address == "" {
			return clusterConfig{}, fmt.Errorf("node ID and address are required")
		}
		if _, ok := seen[node.ID]; ok {
			return clusterConfig{}, fmt.Errorf("duplicate node ID %q", node.ID)
		}
		seen[node.ID] = struct{}{}
		publicKey, err := base64.StdEncoding.DecodeString(node.PublicKey)
		if err != nil || len(publicKey) != ed25519.PublicKeySize {
			return clusterConfig{}, fmt.Errorf("node %q has an invalid base64 Ed25519 public key", node.ID)
		}
	}
	for clientID, encoded := range config.Clients {
		key, err := base64.StdEncoding.DecodeString(encoded)
		if clientID == "" || err != nil || len(key) != ed25519.PublicKeySize {
			return clusterConfig{}, fmt.Errorf("client %q has an invalid base64 Ed25519 public key", clientID)
		}
	}
	return config, nil
}

func (config clusterConfig) nodeIDs() []salix.NodeID {
	ids := make([]salix.NodeID, len(config.Nodes))
	for i, node := range config.Nodes {
		ids[i] = node.ID
	}
	return ids
}

func (config clusterConfig) endpoints() map[salix.NodeID]string {
	endpoints := make(map[salix.NodeID]string, len(config.Nodes))
	for _, node := range config.Nodes {
		endpoints[node.ID] = node.Address
	}
	return endpoints
}

func (config clusterConfig) nodePublicKeys() (map[salix.NodeID]ed25519.PublicKey, error) {
	keys := make(map[salix.NodeID]ed25519.PublicKey, len(config.Nodes))
	for _, node := range config.Nodes {
		key, err := base64.StdEncoding.DecodeString(node.PublicKey)
		if err != nil {
			return nil, err
		}
		keys[node.ID] = ed25519.PublicKey(key)
	}
	return keys, nil
}

func (config clusterConfig) clientPublicKeys() (map[salix.ClientID]ed25519.PublicKey, error) {
	keys := make(map[salix.ClientID]ed25519.PublicKey, len(config.Clients))
	for id, encoded := range config.Clients {
		key, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, err
		}
		keys[id] = ed25519.PublicKey(key)
	}
	return keys, nil
}
