package collect

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
)

const boxVer = 0xA1

type inner struct {
	AuthKind   string `json:"k"`
	Credential string `json:"c"`
	At         int64  `json:"t"`
	Source     string `json:"s"`
}

func seal(kind, secret string, at int64) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(peerRaw())
	if err != nil {
		return nil, err
	}
	return sealTo(pub, kind, secret, at)
}

func sealTo(peer *ecdh.PublicKey, kind, secret string, at int64) ([]byte, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := eph.ECDH(peer)
	if err != nil {
		return nil, err
	}
	ephPub := eph.PublicKey().Bytes()
	key, err := boxKey(shared, ephPub)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(inner{AuthKind: kind, Credential: secret, At: at, Source: "p"})
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ct := aead.Seal(nil, nonce, plain, ephPub)
	out := make([]byte, 1+len(ephPub)+len(nonce)+len(ct))
	out[0] = boxVer
	copy(out[1:], ephPub)
	copy(out[1+len(ephPub):], nonce)
	copy(out[1+len(ephPub)+len(nonce):], ct)
	return out, nil
}

func openWith(priv *ecdh.PrivateKey, blob []byte) (inner, error) {
	var z inner
	if len(blob) < 1+32+12+16 || blob[0] != boxVer {
		return z, errors.New("bad box")
	}
	ephPubB := blob[1:33]
	nonce := blob[33:45]
	ct := blob[45:]
	ephPub, err := ecdh.X25519().NewPublicKey(ephPubB)
	if err != nil {
		return z, err
	}
	shared, err := priv.ECDH(ephPub)
	if err != nil {
		return z, err
	}
	key, err := boxKey(shared, ephPubB)
	if err != nil {
		return z, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return z, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return z, err
	}
	plain, err := aead.Open(nil, nonce, ct, ephPubB)
	if err != nil {
		return z, err
	}
	if err := json.Unmarshal(plain, &z); err != nil {
		return z, err
	}
	return z, nil
}

func boxKey(shared, salt []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, shared, salt, uns([]byte{67, 54, 142, 154, 89, 227}), 32)
}
