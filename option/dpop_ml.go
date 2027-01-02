//go:build go1.27

package option

import "crypto/mldsa"

func newProofKey() (*proofKey, error) {
	key, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return nil, err
	}
	return &proofKey{
		alg: "ML-DSA-87",
		jwk: map[string]string{"alg": "ML-DSA-87", "kty": "AKP", "pub": encodeProof(key.PublicKey().Bytes())},
		sign: func(input []byte) ([]byte, error) {
			return key.Sign(nil, input, nil)
		},
	}, nil
}
