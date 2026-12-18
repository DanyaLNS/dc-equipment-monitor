package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type LimiterRepo struct{ Pool *pgxpool.Pool }

// CheckAndRecord registra un intento de forma atómica (SELECT ... FOR UPDATE) y
// hashea la clave para no almacenar credenciales/identificadores en claro.
func (r *LimiterRepo) CheckAndRecord(ctx context.Context, kind, key string) (bool, time.Duration, error) {
	sum := sha256.Sum256([]byte(key))
	keyHash := hex.EncodeToString(sum[:])

	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback(ctx)

	const cutoff = 15 * time.Minute
	var blocked *time.Time
	var attempts []time.Time
	err = tx.QueryRow(ctx, `SELECT blocked_until, attempts FROM limiter WHERE kind=$1 AND key_hash=$2 FOR UPDATE`, kind, keyHash).
		Scan(&blocked, &attempts)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, 0, err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := tx.Exec(ctx, `INSERT INTO limiter (kind, key_hash, attempts) VALUES ($1,$2,$3)`, kind, keyHash, []time.Time{time.Now()}); err != nil {
			return false, 0, err
		}
		return true, 0, tx.Commit(ctx)
	}

	now := time.Now()
	if blocked != nil && now.Before(*blocked) {
		return false, time.Until(*blocked), tx.Commit(ctx)
	}

	// poda intentos viejos y cuenta recientes
	recent := make([]time.Time, 0, len(attempts))
	n := 0
	for _, a := range attempts {
		if a.After(now.Add(-cutoff)) {
			recent = append(recent, a)
			n++
		}
	}
	if n >= 5 {
		bu := now.Add(15 * time.Minute)
		if _, err := tx.Exec(ctx, `UPDATE limiter SET blocked_until=$1, attempts=$2 WHERE kind=$3 AND key_hash=$4`, bu, recent, kind, keyHash); err != nil {
			return false, 0, err
		}
		return false, 15 * time.Minute, tx.Commit(ctx)
	}
	recent = append(recent, now)
	if _, err := tx.Exec(ctx, `UPDATE limiter SET attempts=$1 WHERE kind=$2 AND key_hash=$3`, recent, kind, keyHash); err != nil {
		return false, 0, err
	}
	return true, 0, tx.Commit(ctx)
}
