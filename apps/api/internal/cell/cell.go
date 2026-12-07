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
//   - NEXTGEN_CELL_HOP_SECRET is the control plane's hop secret. Each cell's
//     hops are signed with a key derived from it for that cell and carry the
//     cell as audience. A cell verifies with NEXTGEN_CELL_HOP_KEY (its own
//     derived key) when set, else derives it from the secret too.
//   - A project secret a cell issues starts with zsk_<project>. (see
//     domain.CellSecretPrefix): it enters at the entry cell, which finds
//     the project's cell in its copy of the placements and relays it there
//     once.
//   - NEXTGEN_CELL_BYPASS is the Vercel deployment-protection bypass a hop
//     needs on a protected preview (default VERCEL_AUTOMATION_BYPASS_SECRET).
//   - NEXTGEN_CELL_BASE is the origin cells are reached at (default
//     https://$VERCEL_URL, the same deployment).
//   - NEXTGEN_CELL_DIRECTORY_DSN is the control plane's own database, where
//     the directory table lives.
//
// A hop and a ticket name a person, never a grant: the cell asks the control
// plane's Check (AuthzCheckPath) what the person may do, and caches the
// answer briefly (Remote).
//
// Known gaps, on purpose for the POC: a cell's public base carries no /<id>
// (issuers and links it builds name the bare origin), and the directory has
// no move story beyond a short cache.
package cell

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// HopPrefix starts the bearer a control plane sends a cell.
const HopPrefix = "cellhop."

// HopScope is what a project secret may do. A hop no longer acts as one: it
// names the person the control plane authenticated, and the cell asks the
// control plane's Check what they may do. Kept for the cell's own create.
var HopScope = []string{"project.write", "project.read"}

const hopTTL = 30 * time.Second

// Config is the environment's cell configuration.
type Config struct {
	Self   string
	Cells  []string
	Secret []byte
	HopKey []byte
	Bypass string
	Base   string
	// Bases addresses a server directly, by cell id ("cp" for the control
	// plane): NEXTGEN_CELL_BASES="cp=https://...,eu1=https://...". A server
	// without an entry is Base + "/" + id, which an edge's path routing
	// (vercel.json, a load balancer's URL map) sends on to it.
	Bases     map[string]string
	Directory string
	// PlatformLocal turns on the global control plane mode
	// (NEXTGEN_CELL_PLATFORM_LOCAL=on): a cell reads platform data (people,
	// sessions, tokens, grants, the directory) from a read-only copy of the
	// control plane's database in its own region (PlatformDSN) and confirms
	// what it does not find on the control plane's primary
	// (PlatformPrimaryDSN), instead of asking the control plane. On a control
	// plane it only sends the console to cells directly (PlatformRouteCookie).
	PlatformLocal      bool
	PlatformDSN        string
	PlatformPrimaryDSN string
	// PlatformFailClosedAfter is how far behind the copy may be, with the
	// primary unreachable, before a request a platform credential
	// authenticates fails closed (503): NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER,
	// a Go duration, DefaultPlatformFailClosedAfter when unset. A global
	// database's switchover leaves the copies it does not involve without new
	// data for a minute or more.
	PlatformFailClosedAfter time.Duration
}

// DefaultPlatformFailClosedAfter is PlatformFailClosedAfter's default: above
// the 47 to 93 s a planned Aurora Global Database switchover left the other
// copies stale in our test.
const DefaultPlatformFailClosedAfter = 120 * time.Second

// platformFailClosedAfter reads NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER: a
// positive Go duration, else the default.
func platformFailClosedAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return DefaultPlatformFailClosedAfter
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		slog.Error("cell: NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER is not a positive duration; using the default",
			slog.String("value", v), slog.Duration("default", DefaultPlatformFailClosedAfter))
		return DefaultPlatformFailClosedAfter
	}
	return d
}

// CellBase is where a request for the cell (or ControlPlanePath) goes.
func (c Config) CellBase(id string) string {
	if b := c.Bases[id]; b != "" {
		return b
	}
	return c.Base + "/" + id
}

// ControlPlaneBase is where a cell asks the control plane (Check, claims,
// the placement feed): its direct base when one is set, else Base, whose
// edge routes those well-known paths to the control plane.
func (c Config) ControlPlaneBase() string {
	if b := c.Bases[ControlPlanePath]; b != "" {
		return b
	}
	return c.Base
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
			HopKey:    []byte(os.Getenv("NEXTGEN_CELL_HOP_KEY")),
			Bypass:    strings.TrimSpace(os.Getenv("NEXTGEN_CELL_BYPASS")),
			Base:      strings.TrimRight(strings.TrimSpace(os.Getenv("NEXTGEN_CELL_BASE")), "/"),
			Directory: os.Getenv("NEXTGEN_CELL_DIRECTORY_DSN"),

			PlatformLocal:      isOn(os.Getenv("NEXTGEN_CELL_PLATFORM_LOCAL")),
			PlatformDSN:        strings.TrimSpace(os.Getenv("NEXTGEN_CELL_PLATFORM_DSN")),
			PlatformPrimaryDSN: strings.TrimSpace(os.Getenv("NEXTGEN_CELL_PLATFORM_PRIMARY_DSN")),

			PlatformFailClosedAfter: platformFailClosedAfter(os.Getenv("NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER")),
		}
		for entry := range strings.SplitSeq(os.Getenv("NEXTGEN_CELL_BASES"), ",") {
			id, base, ok := strings.Cut(strings.TrimSpace(entry), "=")
			if id, base = strings.TrimSpace(id), strings.TrimRight(strings.TrimSpace(base), "/"); ok && id != "" && base != "" {
				if loaded.Bases == nil {
					loaded.Bases = map[string]string{}
				}
				loaded.Bases[id] = base
			}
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

func isOn(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "on", "true", "yes":
		return true
	}
	return false
}

// ReadsPlatformLocally reports whether this cell reads platform data from
// its own copy of the control plane's database (the global control plane
// mode): the mode is on and both databases are named.
func (c Config) ReadsPlatformLocally() bool {
	return c.IsCell() && c.PlatformLocal && c.PlatformDSN != "" && c.PlatformPrimaryDSN != ""
}

// IsCell reports whether this server is a cell.
func (c Config) IsCell() bool { return c.Self != "" }

// IsControlPlane reports whether this server places projects in cells.
func (c Config) IsControlPlane() bool { return !c.IsCell() && len(c.Cells) > 0 }

// Knows reports whether id is a cell this control plane may use.
func (c Config) Knows(id string) bool { return slices.Contains(c.Cells, id) }

type hopClaims struct {
	Project string `json:"p"`
	// Cell is the hop's audience: the one cell that may accept it.
	Cell    string `json:"c"`
	Expires int64  `json:"e"`
	// User and Home are the person the control plane authenticated: a user
	// of Home (the platform project for console people).
	User string `json:"u"`
	Home string `json:"h"`
	// Ceiling and Limited carry a token's scopes when the person called with
	// one (an access token or a personal access token): the cell holds the
	// call to them as the control plane would have.
	Ceiling []string `json:"s,omitempty"`
	Limited bool     `json:"l,omitempty"`
	// Request binds the hop to the one request it was signed for
	// (RequestBinding: method, path, query and body), so a hop read off one
	// request cannot carry another.
	Request string `json:"r"`
}

// Person is who a hop acts for, as the control plane authenticated them.
type Person struct {
	User    string
	Home    string
	Ceiling []string
	Limited bool
}

// Hop is what a verified hop says.
type Hop struct {
	Project string
	Person  Person
	// Request is the RequestBinding the hop was signed for.
	Request string
}

// RequestBinding names one request: its method, path (decoded, without a
// cell prefix), raw query and body. The control plane signs it into a hop and
// the cell compares it with the request it got.
func RequestBinding(method, path, rawQuery string, body []byte) string {
	h := sha256.Sum256([]byte("cell-request:" + method + "\n" + path + "\n" + rawQuery + "\n" + bodyHash(body)))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// SignHop returns the bearer that lets cellID serve one request about
// projectID for person, for a short while. It is signed with that cell's own
// key, derived from the control plane's secret, so a hop for one cell is
// worthless in any other, and a cell given only its own key
// (NEXTGEN_CELL_HOP_KEY) cannot mint hops for another. A hop grants nothing
// by itself: the cell asks the control plane's Check what the person may do.
func (c Config) SignHop(projectID, cellID string, person Person, request string) (string, error) {
	if len(c.Secret) == 0 {
		return "", errors.New("cell: NEXTGEN_CELL_HOP_SECRET is not set")
	}
	if person.User == "" || person.Home == "" {
		return "", errors.New("cell: a hop names the person it acts for")
	}
	if request == "" {
		return "", errors.New("cell: a hop names the request it is for")
	}
	payload, err := json.Marshal(hopClaims{Project: projectID, Cell: cellID, Expires: time.Now().Add(hopTTL).Unix(),
		User: person.User, Home: person.Home, Ceiling: person.Ceiling, Limited: person.Limited, Request: request})
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	return HopPrefix + body + "." + sign(c.hopKey(cellID), body), nil
}

// MintSecret is how a project secret is handed out: on a cell, with the
// project in front (domain.CellSecretPrefix, zsk_<project>.<jwe>), so any
// server finds the project's cell in its copy of the placements and a cell
// that no longer holds the project can still name it; anywhere else, as it
// is.
func (c Config) MintSecret(projectID, jwe string) string {
	if !c.IsCell() || jwe == "" || !domain.ValidCellSecretProject(projectID) {
		return jwe
	}
	return domain.CellSecretPrefix + projectID + "." + jwe
}

// hopKey is the key hops for cellID are signed with: NEXTGEN_CELL_HOP_KEY on
// the cell itself when set, otherwise HMAC(secret, "cell-hop:"+cellID).
func (c Config) hopKey(cellID string) []byte {
	if cellID == c.Self && len(c.HopKey) > 0 {
		return c.HopKey
	}
	m := hmac.New(sha256.New, c.Secret)
	m.Write([]byte("cell-hop:" + cellID))
	return m.Sum(nil)
}

// VerifyHop returns what a hop bearer says, if its signature holds and it
// has not expired.
func (c Config) VerifyHop(bearer string) (Hop, error) {
	if len(c.Secret) == 0 && len(c.HopKey) == 0 {
		return Hop{}, errors.New("cell: hops are off (no NEXTGEN_CELL_HOP_SECRET or NEXTGEN_CELL_HOP_KEY)")
	}
	rest, ok := strings.CutPrefix(bearer, HopPrefix)
	if !ok {
		return Hop{}, errors.New("cell: not a hop")
	}
	body, sig, ok := strings.Cut(rest, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(sign(c.hopKey(c.Self), body))) {
		return Hop{}, errors.New("cell: hop signature does not hold")
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return Hop{}, fmt.Errorf("cell: hop payload: %w", err)
	}
	var claims hopClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return Hop{}, fmt.Errorf("cell: hop payload: %w", err)
	}
	if time.Now().Unix() > claims.Expires {
		return Hop{}, errors.New("cell: hop expired")
	}
	if claims.Project == "" {
		return Hop{}, errors.New("cell: hop names no project")
	}
	if claims.Cell != c.Self {
		return Hop{}, errors.New("cell: hop is for another cell")
	}
	if claims.User == "" || claims.Home == "" {
		return Hop{}, errors.New("cell: hop names no person")
	}
	if claims.Request == "" {
		return Hop{}, errors.New("cell: hop names no request")
	}
	return Hop{Project: claims.Project, Request: claims.Request,
		Person: Person{User: claims.User, Home: claims.Home, Ceiling: claims.Ceiling, Limited: claims.Limited}}, nil
}

// FeedPrefix starts the bearer a cell reads the control plane's placement
// feed with.
const FeedPrefix = "cellfeed."

const feedTTL = 5 * time.Minute

// SignFeed returns the bearer this cell reads the placement feed with:
// cellfeed.<cell>.<unix>.<sig>, signed with the cell's own hop key, so the
// control plane knows which cell asks and no one else can.
func (c Config) SignFeed(now time.Time) (string, error) {
	if !c.IsCell() || len(c.Secret) == 0 && len(c.HopKey) == 0 {
		return "", errors.New("cell: no hop key to sign the feed request with")
	}
	body := c.Self + "." + fmt.Sprint(now.Unix())
	return FeedPrefix + body + "." + sign(c.hopKey(c.Self), "cell-feed:"+body), nil
}

// VerifyFeed returns the cell a feed bearer was signed by, if the control
// plane knows the cell, the signature holds and it is recent.
func (c Config) VerifyFeed(bearer string, now time.Time) (string, error) {
	if len(c.Secret) == 0 {
		return "", errors.New("cell: no hop secret")
	}
	rest, ok := strings.CutPrefix(bearer, FeedPrefix)
	if !ok {
		return "", errors.New("cell: not a feed bearer")
	}
	cellID, rest, ok := strings.Cut(rest, ".")
	if !ok || !c.Knows(cellID) {
		return "", errors.New("cell: feed bearer names no known cell")
	}
	ts, sig, ok := strings.Cut(rest, ".")
	if !ok {
		return "", errors.New("cell: malformed feed bearer")
	}
	var unix int64
	if _, err := fmt.Sscan(ts, &unix); err != nil {
		return "", errors.New("cell: malformed feed bearer")
	}
	if d := now.Sub(time.Unix(unix, 0)); d > feedTTL || d < -feedTTL {
		return "", errors.New("cell: feed bearer expired")
	}
	if !hmac.Equal([]byte(sig), []byte(sign(c.hopKey(cellID), "cell-feed:"+cellID+"."+ts))) {
		return "", errors.New("cell: feed signature does not hold")
	}
	// Answer with the configured name, not the caller's copy of it.
	for _, known := range c.Cells {
		if known == cellID {
			return known, nil
		}
	}
	return "", errors.New("cell: feed bearer names no known cell")
}

func sign(key []byte, body string) string {
	m := hmac.New(sha256.New, key)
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
