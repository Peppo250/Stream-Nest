package p2p

import (
	"os"

	"github.com/libp2p/go-libp2p/core/crypto"
)

// LoadOrCreateIdentity persists a keypair so this server's Peer ID stays
// stable across restarts — this is the device's permanent identity,
// analogous to how the JWT secret is generated once and reused.
func LoadOrCreateIdentity(keyPath string) (crypto.PrivKey, error) {
	data, err := os.ReadFile(keyPath)
	if err == nil {
		return crypto.UnmarshalPrivateKey(data)
	}

	priv, _, err := crypto.GenerateKeyPair(crypto.Ed25519, -1)
	if err != nil {
		return nil, err
	}
	bytes, err := crypto.MarshalPrivateKey(priv)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, bytes, 0600); err != nil {
		return nil, err
	}
	return priv, nil
}
