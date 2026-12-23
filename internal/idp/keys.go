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
	"time"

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

// SigningKeyInfo is the admin-facing metadata of a signing key (never includes private material).
type SigningKeyInfo struct {
	KID       string     `json:"kid"`
	Algorithm string     `json:"alg"`
	Active    bool       `json:"active"`
	Current   bool       `json:"current"`
	CreatedAt time.Time  `json:"createdAt"`
	RetiredAt *time.Time `json:"retiredAt"`
}

type keySet struct {
	pool *pgxpool.Pool
	mu   sync.Mutex
	keys []*signingKey
}

func newKeySet(pool *pgxpool.Pool) *keySet {
	return &keySet{pool: pool}
}

// generateAndInsert creates a fresh RSA-2048 key and stores it as the newest active key.
func (k *keySet) generateAndInsert(ctx context.Context) (string, error) {
	kid := "va-" + randomHexStr(8)
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return "", err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return "", err
	}
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	if _, err := k.pool.Exec(ctx, `INSERT INTO oidc_signing_keys(kid, alg, private_pem, public_pem, active) VALUES ($1,'RS256',$2,$3,true)`, kid, string(privPEM), string(pubPEM)); err != nil {
		return "", err
	}
	k.keys = append([]*signingKey{{id: kid, alg: jose.RS256, key: priv}}, k.keys...)
	return kid, nil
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
	k.keys = keys
	if len(keys) == 0 {
		_, err = k.generateAndInsert(ctx)
		return err
	}
	return nil
}

func (k *keySet) load(ctx context.Context) ([]*signingKey, error) {
	rows, err := k.pool.Query(ctx, `SELECT kid, private_pem FROM oidc_signing_keys WHERE active ORDER BY created_at DESC, kid DESC LIMIT 10`)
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

// reload refreshes the in-memory cache from the database.
func (k *keySet) reload(ctx context.Context) error {
	keys, err := k.load(ctx)
	if err != nil {
		return err
	}
	k.keys = keys
	return nil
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

// rotate generates a new signing key and marks all previous active keys as retired.
// Retired keys stay in the JWKS (active=true) so tokens already issued remain verifiable,
// until prune deactivates them after the grace period.
func (k *keySet) rotate(ctx context.Context) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.ensureLocked(ctx); err != nil {
		return "", err
	}
	if _, err := k.pool.Exec(ctx, `UPDATE oidc_signing_keys SET retired_at=COALESCE(retired_at, now()) WHERE active AND retired_at IS NULL`); err != nil {
		return "", err
	}
	kid, err := k.generateAndInsert(ctx)
	if err != nil {
		return "", err
	}
	if err := k.reloadLocked(ctx); err != nil {
		return "", err
	}
	if len(k.keys) == 0 || k.keys[0].id != kid {
		return "", errors.New("rotation failed: new key is not current")
	}
	return kid, nil
}

// prune deactivates retired keys whose retired_at is older than the grace period.
// It never deactivates a key that has not been retired, so at least one active key remains.
func (k *keySet) prune(ctx context.Context, grace time.Duration) (int64, error) {
	if grace < 0 {
		return 0, errors.New("宽限期不能为负数")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	seconds := int64(grace.Seconds())
	tag, err := k.pool.Exec(ctx, `UPDATE oidc_signing_keys SET active=false
		WHERE active AND retired_at IS NOT NULL AND retired_at <= now() - make_interval(secs => $1)`, seconds)
	if err != nil {
		return 0, err
	}
	if err := k.reloadLocked(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// list returns metadata of active keys, newest (current) first.
func (k *keySet) list(ctx context.Context) ([]SigningKeyInfo, error) {
	if err := k.ensure(ctx); err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	rows, err := k.pool.Query(ctx, `SELECT kid, alg, active, created_at, retired_at FROM oidc_signing_keys WHERE active ORDER BY created_at DESC, kid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	current := ""
	if len(k.keys) > 0 {
		current = k.keys[0].id
	}
	out := []SigningKeyInfo{}
	for rows.Next() {
		var info SigningKeyInfo
		if err := rows.Scan(&info.KID, &info.Algorithm, &info.Active, &info.CreatedAt, &info.RetiredAt); err != nil {
			return nil, err
		}
		info.Current = info.KID == current
		out = append(out, info)
	}
	return out, rows.Err()
}

// ensureLocked is ensure() for callers that already hold k.mu.
func (k *keySet) ensureLocked(ctx context.Context) error {
	if len(k.keys) > 0 {
		return nil
	}
	return k.reloadLocked(ctx)
}

func (k *keySet) reloadLocked(ctx context.Context) error {
	keys, err := k.load(ctx)
	if err != nil {
		return err
	}
	k.keys = keys
	return nil
}

func randomHexStr(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
