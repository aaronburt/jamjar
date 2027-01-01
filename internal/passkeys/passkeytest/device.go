package passkeytest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	flagPresent  = 0x01
	flagUnlocked = 0x04
	flagAttested = 0x40
)

type Device struct {
	Origin   string
	Host     string
	Unlocked bool
	Count    uint32

	key    *ecdsa.PrivateKey
	id     []byte
	userID string
}

func NewDevice(t *testing.T, origin, host string) *Device {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	id := make([]byte, 16)
	_, err = rand.Read(id)
	require.NoError(t, err)
	return &Device{Origin: origin, Host: host, Unlocked: true, key: key, id: id}
}

func (d *Device) ID() string {
	return encode(d.id)
}

func (d *Device) Create(t *testing.T, options []byte) string {
	t.Helper()
	var asked struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
			User      struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"publicKey"`
	}
	require.NoError(t, json.Unmarshal(options, &asked), string(options))
	d.userID = asked.PublicKey.User.ID

	public, err := d.key.PublicKey.Bytes()
	require.NoError(t, err)
	attested := make([]byte, 16, 128)
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(d.id)))
	attested = append(attested, d.id...)
	attested = append(attested, 0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21, 0x58, 0x20)
	attested = append(attested, public[1:33]...)
	attested = append(attested, 0x22, 0x58, 0x20)
	attested = append(attested, public[33:]...)
	authenticator := append(d.authenticatorData(flagAttested), attested...)

	var attestation bytes.Buffer
	attestation.WriteString("\xa3\x63fmt\x64none\x67attStmt\xa0\x68authData\x59")
	require.NoError(t, binary.Write(&attestation, binary.BigEndian, uint16(len(authenticator))))
	attestation.Write(authenticator)
	return d.answer(t, map[string]string{
		"clientDataJSON":    encode(d.clientData(t, "webauthn.create", asked.PublicKey.Challenge)),
		"attestationObject": encode(attestation.Bytes()),
	})
}

func (d *Device) Use(t *testing.T, options []byte) string {
	t.Helper()
	var asked struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	require.NoError(t, json.Unmarshal(options, &asked), string(options))

	authenticator := d.authenticatorData(0)
	client := d.clientData(t, "webauthn.get", asked.PublicKey.Challenge)
	clientHash := sha256.Sum256(client)
	signed := sha256.Sum256(append(bytes.Clone(authenticator), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, d.key, signed[:])
	require.NoError(t, err)
	return d.answer(t, map[string]string{
		"clientDataJSON":    encode(client),
		"authenticatorData": encode(authenticator),
		"signature":         encode(signature),
		"userHandle":        d.userID,
	})
}

func (d *Device) authenticatorData(extra byte) []byte {
	host := sha256.Sum256([]byte(d.Host))
	flags := flagPresent | extra
	if d.Unlocked {
		flags |= flagUnlocked
	}
	return binary.BigEndian.AppendUint32(append(host[:], flags), d.Count)
}

func (d *Device) clientData(t *testing.T, kind, challenge string) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": d.Origin, "crossOrigin": false})
	require.NoError(t, err)
	return data
}

func (d *Device) answer(t *testing.T, response map[string]string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"id":                     encode(d.id),
		"rawId":                  encode(d.id),
		"type":                   "public-key",
		"response":               response,
		"clientExtensionResults": map[string]any{},
	})
	require.NoError(t, err)
	return string(body)
}

func encode(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}
