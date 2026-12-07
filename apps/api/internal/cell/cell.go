// Package cell is the project-cell proof of concept (Cloud SQL POC, Dec 2026):
// a control plane that owns the platform project (console users, teams,
// sessions) and a directory of which cell holds each project, and cells that
// hold the projects' data, each behind a path prefix on the one public origin
// (/eu1, /us1).
//
// It is deliberately small and configured from the environment only:
//
//   - NEXTGEN_CELL_ID names the cell this server is (set by the launcher of a
//     cell build). A cell strips its own /<id> prefix from every request and
//     accepts the control plane's signed hop as a project secret for one
//     project.
//   - NEXTGEN_CELLS lists the cells a control plane may place projects in
//     ("eu1,us1"). With it set, the server is the control plane: a project
//     created with ?cell=<id> (or the X-Zitadel-Cell header) is created in
//     that cell, a stub of it stays in the control plane (name, owning team,
//     so the console lists it and authorizes people on it), and the
//     directory remembers its cell. Every later request that names the
//     project is authorized here and forwarded once to its cell.
//   - NEXTGEN_CELL_HOP_SECRET signs the hop (HMAC-SHA256), shared by both sides.
//   - NEXTGEN_CELL_BYPASS is the Vercel deployment-protection bypass a hop
//     needs on a protected preview (default VERCEL_AUTOMATION_BYPASS_SECRET).
//   - NEXTGEN_CELL_BASE is the origin cells are reached at (default
//     https://$VERCEL_URL, the same deployment).
//   - NEXTGEN_CELL_DIRECTORY_DSN is the control plane's own database, where
//     the directory table lives.
//
// Known gaps, on purpose for the POC: a cell's public base carries no /<id>
// (issuers and links it builds name the bare origin), the forwarding checks
// read access only (any member who can read a project may write through the
// hop), and the directory has no revocation or move story.
package cell

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// HopPrefix starts the bearer a control plane sends a cell.
const HopPrefix = "cellhop."

// HopScope is what a hop may do: what a project secret may.
var HopScope = []string{"project.write", "project.read"}

const hopTTL = 2 * time.Minute

// Config is the environment's cell configuration.
type Config struct {
	Self      string
	Cells     []string
	Secret    []byte
	Bypass    string
	Base      string
	Directory string
}

var (
	loadOnce sync.Once
	loaded   Config
)

// Load reads the configuration once.
func Load() Config {
	loadOnce.Do(func() {
		loaded = Config{
			Self:      strings.TrimSpace(os.Getenv("NEXTGEN_CELL_ID")),
			Secret:    []byte(os.Getenv("NEXTGEN_CELL_HOP_SECRET")),
			Bypass:    strings.TrimSpace(os.Getenv("NEXTGEN_CELL_BYPASS")),
			Base:      strings.TrimRight(strings.TrimSpace(os.Getenv("NEXTGEN_CELL_BASE")), "/"),
			Directory: os.Getenv("NEXTGEN_CELL_DIRECTORY_DSN"),
		}
		for c := range strings.SplitSeq(os.Getenv("NEXTGEN_CELLS"), ",") {
			if c = strings.TrimSpace(c); c != "" {
				loaded.Cells = append(loaded.Cells, c)
			}
		}
		if loaded.Bypass == "" {
			// Vercel sets this on every deployment of a project that has a
			// "Protection Bypass for Automation" secret.
			loaded.Bypass = strings.TrimSpace(os.Getenv("VERCEL_AUTOMATION_BYPASS_SECRET"))
		}
		if loaded.Base == "" {
			if host := os.Getenv("VERCEL_URL"); host != "" {
				loaded.Base = "https://" + host
			}
		}
	})
	return loaded
}

// IsCell reports whether this server is a cell.
func (c Config) IsCell() bool { return c.Self != "" }

// IsControlPlane reports whether this server places projects in cells.
func (c Config) IsControlPlane() bool { return !c.IsCell() && len(c.Cells) > 0 }

// Knows reports whether id is a cell this control plane may use.
func (c Config) Knows(id string) bool { return slices.Contains(c.Cells, id) }

type hopClaims struct {
	Project string `json:"p"`
	Expires int64  `json:"e"`
}

// SignHop returns the bearer that lets a cell act on projectID as its secret
// would, for a short while.
func (c Config) SignHop(projectID string) (string, error) {
	if len(c.Secret) == 0 {
		return "", errors.New("cell: NEXTGEN_CELL_HOP_SECRET is not set")
	}
	payload, err := json.Marshal(hopClaims{Project: projectID, Expires: time.Now().Add(hopTTL).Unix()})
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	return HopPrefix + body + "." + c.sign(body), nil
}

// VerifyHop returns the project a hop bearer names, if its signature holds
// and it has not expired.
func (c Config) VerifyHop(bearer string) (string, error) {
	if len(c.Secret) == 0 {
		return "", errors.New("cell: hops are off (no NEXTGEN_CELL_HOP_SECRET)")
	}
	rest, ok := strings.CutPrefix(bearer, HopPrefix)
	if !ok {
		return "", errors.New("cell: not a hop")
	}
	body, sig, ok := strings.Cut(rest, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(c.sign(body))) {
		return "", errors.New("cell: hop signature does not hold")
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", fmt.Errorf("cell: hop payload: %w", err)
	}
	var claims hopClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return "", fmt.Errorf("cell: hop payload: %w", err)
	}
	if time.Now().Unix() > claims.Expires {
		return "", errors.New("cell: hop expired")
	}
	if claims.Project == "" {
		return "", errors.New("cell: hop names no project")
	}
	return claims.Project, nil
}

func (c Config) sign(body string) string {
	m := hmac.New(sha256.New, c.Secret)
	m.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

type requestedCellKey struct{}

// WithRequestedCell records the cell a request asks its project to be
// created in.
func WithRequestedCell(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestedCellKey{}, id)
}

// RequestedCell is the cell a create asked for, if any.
func RequestedCell(ctx context.Context) string {
	id, _ := ctx.Value(requestedCellKey{}).(string)
	return id
}

type creatorKey struct{}

// WithCreator records the person a console session signs in, for a create
// the control plane places in a cell.
func WithCreator(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, creatorKey{}, userID)
}

// Creator is the person WithCreator recorded, if any.
func Creator(ctx context.Context) string {
	id, _ := ctx.Value(creatorKey{}).(string)
	return id
}
