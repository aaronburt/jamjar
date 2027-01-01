package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const (
	KeyVariable = "JAMJAR_MASTER_KEY"

	masterKeyLength = 64
	sealingKeySize  = 32
	purpose         = "jamjar provider keys v1"
)

type Vault struct {
	sealer cipher.AEAD
}

func New(masterKey string) (*Vault, error) {
	master, err := hex.DecodeString(masterKey)
	if err != nil || len(masterKey) != masterKeyLength {
		return nil, fmt.Errorf("%s must be %d hex characters: run ./scripts/setup.sh to write one", KeyVariable, masterKeyLength)
	}
	sealingKey, err := hkdf.Key(sha256.New, master, nil, purpose, sealingKeySize)
	if err != nil {
		return nil, fmt.Errorf("derive the sealing key: %w", err)
	}
	block, err := aes.NewCipher(sealingKey)
	if err != nil {
		return nil, fmt.Errorf("prepare the sealing key: %w", err)
	}
	sealer, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("prepare the sealing key: %w", err)
	}
	return &Vault{sealer: sealer}, nil
}

func (v *Vault) Seal(name, secret string) []byte {
	return v.sealer.Seal(nil, nil, []byte(secret), []byte(name))
}

func (v *Vault) Open(name string, sealed []byte) (string, error) {
	secret, err := v.sealer.Open(nil, nil, sealed, []byte(name))
	if err != nil {
		return "", fmt.Errorf("open the saved secret of %s: %w", name, err)
	}
	return string(secret), nil
}
