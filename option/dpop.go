package option

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type proofKey struct {
	alg  string
	jwk  map[string]string
	sign func([]byte) ([]byte, error)
}

func encodeProof(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// RFC 9449. Keep a single ephemeral key across renewals. Every attempt,
// including retries, gets a fresh proof over the final method and URL.
func (c *workloadCredentials) authorize(req *http.Request, token string) error {
	c.once.Do(func() { c.key, c.keyErr = newProofKey() })
	if c.keyErr != nil {
		return c.keyErr
	}
	header, err := json.Marshal(map[string]any{"alg": c.key.alg, "typ": "dpop+jwt", "jwk": c.key.jwk})
	if err != nil {
		return err
	}
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	claims := map[string]any{
		"jti": rand.Text(),
		"iat": time.Now().Unix(),
		"htm": req.Method,
		"htu": req.URL.Scheme + "://" + strings.ToLower(req.URL.Host) + path,
	}
	if token != "" {
		hash := sha256.Sum256([]byte(token))
		claims["ath"] = encodeProof(hash[:])
		req.Header.Set("Authorization", "DPoP "+token)
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return err
	}
	data := encodeProof(header) + "." + encodeProof(body)
	sig, err := c.key.sign([]byte(data))
	if err != nil {
		return err
	}
	req.Header.Set("DPoP", data+"."+encodeProof(sig))
	return nil
}
