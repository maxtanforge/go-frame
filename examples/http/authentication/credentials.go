package authenticated

import (
	"context"
	"crypto/ecdsa"
	"time"

	"github.com/maxtanforge/go-frame/auth/principal"
	"github.com/maxtanforge/go-frame/auth/token"
)

// Credentials pair the issuing and verifying sides of one key set. Issuing is
// not a login flow: the caller has already authenticated the subject by its own
// account checks. A login service keeps the private signing key; services that
// only verify need the public key and the encryption key.
type Credentials struct {
	Issuer   *token.Issuer
	Verifier *token.Verifier
}

// NewCredentials derives a matched issuer and verifier from one key set. ttl is
// the access-token lifetime; zero keeps the fifteen-minute default. The verifier
// accepts the same maximum, so a token never outlives what either side allows.
func NewCredentials(issuer, audience, signingKeyID, encryptionKeyID string, signingKey *ecdsa.PrivateKey, encryptionKey []byte, ttl time.Duration) (Credentials, error) {
	issued, err := token.NewIssuer(token.IssuerOptions{
		Issuer: issuer, Audience: audience,
		SigningKeyID: signingKeyID, SigningKey: signingKey,
		EncryptionKeyID: encryptionKeyID, EncryptionKey: encryptionKey,
		TTL: ttl, MaxTTL: ttl,
	})
	if err != nil {
		return Credentials{}, err
	}
	verified, err := token.NewVerifier(token.VerifierOptions{
		Issuer: issuer, Audience: audience, MaxTTL: ttl,
		SigningKeys:    map[string]*ecdsa.PublicKey{signingKeyID: &signingKey.PublicKey},
		EncryptionKeys: map[string][]byte{encryptionKeyID: encryptionKey},
	})
	if err != nil {
		return Credentials{}, err
	}
	return Credentials{Issuer: issued, Verifier: verified}, nil
}

// Issue mints an access token for a subject the caller has already
// authenticated. The result is a credential: never log or audit it.
func (c Credentials) Issue(ctx context.Context, subject principal.Principal) (token.Result, error) {
	return c.Issuer.Issue(ctx, subject)
}
