//go:build !go1.27

package option

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha512"
)

// Older Go toolchains have no crypto/mldsa.
func newProofKey() (*proofKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &proofKey{
		alg: "ES384",
		jwk: map[string]string{"crv": "P-384", "kty": "EC", "x": encodeProof(key.X.FillBytes(make([]byte, 48))), "y": encodeProof(key.Y.FillBytes(make([]byte, 48)))},
		sign: func(input []byte) ([]byte, error) {
			hash := sha512.Sum384(input)
			r, s, err := ecdsa.Sign(rand.Reader, key, hash[:])
			if err != nil {
				return nil, err
			}
			sig := make([]byte, 96)
			r.FillBytes(sig[:48])
			s.FillBytes(sig[48:])
			return sig, nil
		},
	}, nil
}
