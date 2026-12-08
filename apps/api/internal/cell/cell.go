// Package cell runs the cloud's project cells: a control plane that owns the
// platform project (console people, teams, sessions, grants) and a directory
// of which cell holds each project, and cells that hold the projects' data.
// Data residency picks the cell: a person creates a project in a residency
// (eu, us), never in a cell.
//
// The control plane's database is replicated to every region (an Aurora
// Global Database: the writer next to the control plane, a read-only copy
// next to each cell). A cell reads platform data from its region's copy
// (Platform): it authenticates console sessions, personal access tokens and
// access tokens, answers platform people's Checks (PlatformRemote) and finds
// a project's cell (Platform.Placement) without asking the control plane.
// Platform writes stay on the control plane. See platform.go for the lag,
// the staleness fuse and how a cell fails closed.
//
// Routing is done by this package, in the server, on every request:
//
//   - A cell serves what its placements say it holds. A request for a project
//     another cell holds (it entered at the nearest cell) is relayed there
//     once, as it came, and that cell authenticates it. What no cell holds
//     goes to the control plane on its explicit path (/cp/...).
//   - The control plane forwards a person's call about a cell project to the
//     project's cell once, with a signed hop that names the person (MCP tool
//     calls, a console call that reached it).
//   - A project secret a cell issues starts with zsk_<project>. (see
//     domain.CellSecretPrefix), so any server finds its cell by its project.
//
// Configuration, from the environment only:
//
//   - NEXTGEN_CELL_ID names the cell this server is (set by the launcher of a
//     cell build).
//   - NEXTGEN_CELLS lists the cells a control plane may place projects in
//     ("eu1,us1"). With it set, the server is the control plane.
//   - NEXTGEN_CELL_HOP_SECRET is the control plane's hop secret. Each cell's
//     hops, creates and claims are signed with a key derived from it for
//     that cell. A cell verifies with NEXTGEN_CELL_HOP_KEY (its own derived
//     key) when set, else derives it from the secret too.
//   - NEXTGEN_CELL_PLATFORM_DSN is a cell's region copy of the control
//     plane's database, NEXTGEN_CELL_PLATFORM_PRIMARY_DSN its writer; both
//     with a read-only role. NEXTGEN_CELL_PLATFORM_ROLE is the role a cell's
//     checks take on both (cell_auth, ContractRole), which reads only
//     ReadContract; unset, they read with the login's grants.
//   - NEXTGEN_CELL_DIRECTORY_DSN is the control plane's own database, where
//     the directory, heartbeat and epoch tables live.
//   - NEXTGEN_CELL_BASE is the origin servers reach each other at (default
//     https://$VERCEL_URL, the same deployment); NEXTGEN_CELL_BASES names a
//     server's direct origin; NEXTGEN_CELL_BYPASS is the Vercel
//     deployment-protection bypass a relay needs on a protected preview
//     (default VERCEL_AUTOMATION_BYPASS_SECRET).
//
// Known gaps: a cell's public base carries no /<id> (issuers and links it
// builds name the bare origin), and the directory has no move story beyond a
// short cache.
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
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// HopPrefix starts the bearer a control plane sends a cell.
const HopPrefix = "cellhop."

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
	// PlatformDSN is a cell's read-only copy of the control plane's database
	// in its own region, where it reads platform data (people, sessions,
	// tokens, grants, the directory); PlatformPrimaryDSN is the control
	// plane's writer, where it confirms what the copy does not have.
	PlatformDSN        string
	PlatformPrimaryDSN string
	// PlatformRole is the role of the control plane's database a cell's
	// checks take on both of those (NEXTGEN_CELL_PLATFORM_ROLE), "" for the
	// login's own. Set to ContractRole, they read ReadContract and nothing
	// else (D95); the login must be a member of the role.
	PlatformRole string
	// PlatformFailClosedAfter is how far behind the copy may be, with the
	// primary unreachable, before a request a platform credential
	// authenticates fails closed (503): NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER,
	// a Go duration, DefaultPlatformFailClosedAfter when unset. A global
	// database's switchover leaves the copies it does not involve without new
	// data for a minute or more.
	PlatformFailClosedAfter time.Duration
	// Lead is the cell whose function also runs the control plane
	// (NEXTGEN_PLATFORM_LEAD): one function per region serves its cell and,
	// in the lead's region, the platform beside it. Every other cell sends
	// what is the control plane's to the lead, by its cell path. Empty where
	// the control plane is a server of its own (Base + "/cp").
	Lead string

	// s is what New gave this configuration's runtime: shared by every copy
	// of it, nil on a Config built by hand (tests), which then reads no
	// platform data, has no directory and runs no control plane beside it.
	s *shared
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
	if id == ControlPlanePath {
		// The control plane in this process is handed requests in memory
		// (localPlatform); its address is still the lead's path.
		if c.localPlatform() != nil {
			return c.CellBase(c.Self) + "/" + ControlPlanePath
		}
		// The lead's function runs the control plane: its cell path,
		// which passes "/cp" on to it (wrap).
		if c.Lead != "" && c.Lead != c.Self {
			return c.CellBase(c.Lead) + "/" + ControlPlanePath
		}
	}
	return c.Base + "/" + id
}

// ControlPlaneBase is where a cell asks the control plane (claims): its
// direct base when one is set, else Base, whose
// edge routes those well-known paths to the control plane.
func (c Config) ControlPlaneBase() string {
	if b := c.Bases[ControlPlanePath]; b != "" {
		return b
	}
	// A control plane that runs beside a cell is reached on its explicit
	// path, which it strips.
	if c.localPlatform() != nil || c.Lead != "" && c.Lead != c.Self {
		return c.CellBase(ControlPlanePath)
	}
	return c.Base
}

// FromEnv reads the configuration from the environment.
func FromEnv() Config {
	return fromEnv(os.Getenv)
}

func fromEnv(getenv func(string) string) Config {
	loaded := Config{
		Self:      strings.TrimSpace(getenv("NEXTGEN_CELL_ID")),
		Secret:    []byte(getenv("NEXTGEN_CELL_HOP_SECRET")),
		HopKey:    hopKeyFromEnv(getenv("NEXTGEN_CELL_HOP_KEY")),
		Bypass:    strings.TrimSpace(getenv("NEXTGEN_CELL_BYPASS")),
		Base:      strings.TrimRight(strings.TrimSpace(getenv("NEXTGEN_CELL_BASE")), "/"),
		Directory: getenv("NEXTGEN_CELL_DIRECTORY_DSN"),

		PlatformDSN:        strings.TrimSpace(getenv("NEXTGEN_CELL_PLATFORM_DSN")),
		PlatformPrimaryDSN: strings.TrimSpace(getenv("NEXTGEN_CELL_PLATFORM_PRIMARY_DSN")),
		PlatformRole:       strings.TrimSpace(getenv("NEXTGEN_CELL_PLATFORM_ROLE")),

		PlatformFailClosedAfter: platformFailClosedAfter(getenv("NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER")),

		Lead: strings.TrimSpace(getenv("NEXTGEN_PLATFORM_LEAD")),
	}
	for entry := range strings.SplitSeq(getenv("NEXTGEN_CELL_BASES"), ",") {
		id, base, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if id, base = strings.TrimSpace(id), strings.TrimRight(strings.TrimSpace(base), "/"); ok && id != "" && base != "" {
			if loaded.Bases == nil {
				loaded.Bases = map[string]string{}
			}
			loaded.Bases[id] = base
		}
	}
	for c := range strings.SplitSeq(getenv("NEXTGEN_CELLS"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			loaded.Cells = append(loaded.Cells, c)
		}
	}
	if loaded.Bypass == "" {
		// Vercel sets this on every deployment of a project that has a
		// "Protection Bypass for Automation" secret.
		loaded.Bypass = strings.TrimSpace(getenv("VERCEL_AUTOMATION_BYPASS_SECRET"))
	}
	if loaded.Base == "" {
		if host := getenv("VERCEL_URL"); host != "" {
			loaded.Base = "https://" + host
		}
	}
	return loaded
}

// Regional reports whether the control plane runs in a cell's function (the
// lead's) rather than as a server of its own.
func (c Config) Regional() bool {
	return c.IsCell() && (c.Lead != "" || c.localPlatform() != nil)
}

// ReadsPlatform reports whether this cell can read platform data: both of
// the control plane's databases are named.
func (c Config) ReadsPlatform() bool {
	return c.IsCell() && c.PlatformDSN != "" && c.PlatformPrimaryDSN != ""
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
// by itself: the cell's Check decides what the person may do.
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
//
// Without either it is nil, never a key derived from an empty secret (which
// anyone could compute): every verifier refuses a nil key.
func (c Config) hopKey(cellID string) []byte {
	if cellID == c.Self && len(c.HopKey) > 0 {
		return c.HopKey
	}
	if len(c.Secret) == 0 {
		return nil
	}
	return DeriveHopKey(c.Secret, cellID)
}

// DeriveHopKey is the hop key the hop secret derives for cellID: the key a
// cell given only its own (NEXTGEN_CELL_HOP_KEY) holds.
func DeriveHopKey(secret []byte, cellID string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("cell-hop:" + cellID))
	return m.Sum(nil)
}

// DecodeHopKey reads NEXTGEN_CELL_HOP_KEY: the key's 32 bytes in base64,
// standard or URL-safe, padded or not, as an environment variable can carry
// them.
func DecodeHopKey(v string) ([]byte, error) {
	v = strings.TrimSpace(v)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if key, err := enc.DecodeString(v); err == nil {
			if len(key) != sha256.Size {
				return nil, fmt.Errorf("a hop key is %d bytes, this one %d", sha256.Size, len(key))
			}
			return key, nil
		}
	}
	return nil, errors.New("a hop key is base64")
}

// hopKeyFromEnv is NEXTGEN_CELL_HOP_KEY decoded, nil when it is unset or
// not a key: a cell without a key of its own derives nothing and verifies
// nothing, and says so.
func hopKeyFromEnv(v string) []byte {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	key, err := DecodeHopKey(v)
	if err != nil {
		slog.Error("cell: NEXTGEN_CELL_HOP_KEY is not a hop key; ignoring it", slog.Any("error", err))
		return nil
	}
	return key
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
