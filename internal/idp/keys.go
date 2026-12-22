package idp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"sync"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// signingKey implements op.SigningKey for RS256.
type signingKey struct {
	id  string
	alg jose.SignatureAlgorithm
	key *rsa.PrivateKey
}

func (k *signingKey) SignatureAlgorithm() jose.SignatureAlgorithm { return k.alg }
func (k *signingKey) Key() any                                   { return k.key }
func (k *signingKey) ID() string                                 { return k.id }

// publicKey implements op.Key (published via JWKS).
type publicKey struct {
	id  string
	alg jose.SignatureAlgorithm
	key *rsa.PublicKey
}

func (p *publicKey) ID() string                         { return p.id }
func (p *publicKey) Algorithm() jose.SignatureAlgorithm { return p.alg }
func (p *publicKey) Use() string                        { return "sig" }
func (p *publicKey) Key() any                           { return p.key }

type keySet struct {
	pool *pgxpool.Pool
	mu   sync.Mutex
	keys []*signingKey
}

func newKeySet(pool *pgxpool.Pool) *keySet {
	return &keySet{pool: pool}
}

// ensure makes sure at least one active signing key exists, generating an RSA-2048 key on first start.
func (k *keySet) ensure(ctx context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.keys) > 0 {
		return nil
	}
	keys, err := k.load(ctx)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		kid := "va-" + randomHexStr(8)
		priv, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return err
		}
		privDER, err := x509.MarshalPKCS8PrivateKey(priv)
		if err != nil {
			return err
		}
		pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
		if err != nil {
			return err
		}
		privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
		pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
		if _, err := k.pool.Exec(ctx, `INSERT INTO oidc_signing_keys(kid, alg, private_pem, public_pem, active) VALUES ($1,'RS256',$2,$3,true)`, kid, string(privPEM), string(pubPEM)); err != nil {
			return err
		}
		keys = append(keys, &signingKey{id: kid, alg: jose.RS256, key: priv})
	}
	k.keys = keys
	return nil
}

func (k *keySet) load(ctx context.Context) ([]*signingKey, error) {
	rows, err := k.pool.Query(ctx, `SELECT kid, private_pem FROM oidc_signing_keys WHERE active ORDER BY created_at DESC LIMIT 5`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*signingKey
	for rows.Next() {
		var kid, privPEM string
		if err := rows.Scan(&kid, &privPEM); err != nil {
			return nil, err
		}
		blk, _ := pem.Decode([]byte(privPEM))
		if blk == nil {
			return nil, errors.New("invalid signing key pem")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
		if err != nil {
			return nil, err
		}
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("signing key is not RSA")
		}
		out = append(out, &signingKey{id: kid, alg: jose.RS256, key: rsaKey})
	}
	return out, rows.Err()
}

func (k *keySet) current(ctx context.Context) (op.SigningKey, error) {
	if err := k.ensure(ctx); err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.keys) == 0 {
		return nil, fmt.Errorf("no active signing key")
	}
	return k.keys[0], nil
}

func (k *keySet) publicKeys(ctx context.Context) ([]op.Key, error) {
	if err := k.ensure(ctx); err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make([]op.Key, 0, len(k.keys))
	for _, sk := range k.keys {
		out = append(out, &publicKey{id: sk.id, alg: sk.alg, key: &sk.key.PublicKey})
	}
	return out, nil
}

func randomHexStr(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
