package cphttp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
)

// CellKeys are a cell's own signing keys, on the cell (the service's
// CellKeyService).
type CellKeys interface {
	assertion.KeySource
	// HasKey reports whether the cell has an active key, that is, joined.
	HasKey(ctx context.Context) (bool, error)
	// PendingKey returns the key the cell offers the platform next, making
	// and storing it when there is none.
	PendingKey(ctx context.Context) (assertion.Key, error)
	// Activate makes the accepted key keyID the one the cell signs with.
	Activate(ctx context.Context, keyID string) error
}

// NewSignedClient is the HTTP client a cell asks the platform with: every
// request carries an assertion signed with the cell's active key. base sends
// them; http.DefaultTransport when nil.
func NewSignedClient(cellID string, keys assertion.KeySource, base http.RoundTripper) *http.Client {
	//egress:allow operator-configured platform URL a cell calls, not user-injectable (ADR 061, ADR 103)
	return &http.Client{
		Transport: &assertion.Transport{CellID: cellID, Keys: keys, Base: base},
		Timeout:   10 * time.Second,
	}
}

// Join enrolls the cell cellID with the platform at platformURL, with the
// one-time joinToken a platform admin got for it, unless the cell has joined
// already. It offers the cell's pending key, made and stored first, and makes
// it the active key once the platform accepted it. A cell runs it at start
// when it has a token and no key. httpClient sends the unsigned join;
// http.DefaultClient when nil. A refused join wraps [cell.ErrJoinRefused].
func Join(ctx context.Context, httpClient *http.Client, platformURL, cellID, joinToken string, keys CellKeys) error {
	joined, err := keys.HasKey(ctx)
	if err != nil || joined {
		return err
	}
	if joinToken == "" {
		return errors.New("cphttp: the cell has not joined the platform, and has no join token")
	}
	key, err := keys.PendingKey(ctx)
	if err != nil {
		return err
	}
	if httpClient == nil {
		//egress:allow operator-configured platform URL a cell joins, not user-injectable (ADR 061, ADR 103)
		httpClient = http.DefaultClient
	}
	body := cell.JoinRequest{CellID: cellID, JoinToken: joinToken, PublicKey: key.Private.Public().(ed25519.PublicKey)}
	status, raw, err := post(ctx, httpClient, platformURL, cell.PathJoin, body)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK:
		var answer cell.JoinResponse
		if err := json.Unmarshal(raw, &answer); err != nil || answer.CellID != cellID {
			return fmt.Errorf("cphttp: the platform's answer to the join is not the cell's: %s", raw)
		}
	case http.StatusUnauthorized:
		return fmt.Errorf("%w: %s", cell.ErrJoinRefused, raw)
	default:
		return fmt.Errorf("cphttp: the platform answered the join %d: %s", status, raw)
	}
	return keys.Activate(ctx, key.ID)
}

// RotateKey adds a newer key of the cell cellID on the platform, signed with
// the active one through signed (a [NewSignedClient]), then signs with it.
// The old key keeps working on the platform until now plus overlap.
func RotateKey(ctx context.Context, signed *http.Client, platformURL, cellID string, keys CellKeys, overlap time.Duration) error {
	key, err := keys.PendingKey(ctx)
	if err != nil {
		return err
	}
	body := cell.RotateKeyRequest{
		PublicKey:   key.Private.Public().(ed25519.PublicKey),
		RetireAfter: time.Now().Add(overlap).UTC(),
	}
	status, raw, err := post(ctx, signed, platformURL, strings.Replace(cell.PathRotateKey, "{cell_id}", cellID, 1), body)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		return fmt.Errorf("cphttp: the platform answered the new key %d: %s", status, raw)
	}
	return keys.Activate(ctx, key.ID)
}

func post(ctx context.Context, httpClient *http.Client, platformURL, path string, v any) (int, []byte, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(platformURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("cphttp: call the platform: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, fmt.Errorf("cphttp: read the platform's answer: %w", err)
	}
	return resp.StatusCode, raw, nil
}
