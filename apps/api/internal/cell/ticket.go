package cell

import (
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// TicketPrefix starts a cell ticket: the short-lived bearer the control plane
// hands a console person for one project in one cell, so the console's reads
// of that project go to the cell directly instead of through the control
// plane's hop. zct_<cell>_<payload>.<signature>: the cell is in clear so the
// edge routes the ticket by prefix, as it does a zsk_ secret.
const TicketPrefix = "zct_"

// TicketTTL is how long a ticket is good for. The console asks for a new one
// before it runs out; a person whose access is revoked keeps reading the
// project at most this long.
const TicketTTL = 5 * time.Minute

type ticketClaims struct {
	Project string `json:"p"`
	Cell    string `json:"c"`
	User    string `json:"u"`
	Expires int64  `json:"e"`
}

// Ticket is what a verified cell ticket says.
type Ticket struct {
	Project string
	User    string
	Expires time.Time
}

// SignTicket returns a ticket that lets userID read projectID in cellID until
// it expires. It is signed with the cell's hop key under its own label, so a
// ticket is never a hop and a hop never a ticket.
func (c Config) SignTicket(projectID, cellID, userID string, now time.Time) (string, time.Time, error) {
	if len(c.Secret) == 0 {
		return "", time.Time{}, errors.New("cell: NEXTGEN_CELL_HOP_SECRET is not set")
	}
	if projectID == "" || cellID == "" || userID == "" {
		return "", time.Time{}, errors.New("cell: a ticket names a project, a cell and a person")
	}
	exp := now.Add(TicketTTL)
	payload, err := json.Marshal(ticketClaims{Project: projectID, Cell: cellID, User: userID, Expires: exp.Unix()})
	if err != nil {
		return "", time.Time{}, err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	return TicketPrefix + cellID + "_" + body + "." + sign(c.hopKey(cellID), "cell-ticket:"+body), exp, nil
}

// TicketCell is the cell a ticket names in clear, unverified: what the edge
// and a server it reached by mistake route it by.
func TicketCell(bearer string) (string, bool) {
	rest, ok := strings.CutPrefix(bearer, TicketPrefix)
	if !ok {
		return "", false
	}
	id, _, ok := strings.Cut(rest, "_")
	if !ok || id == "" {
		return "", false
	}
	return id, true
}

// VerifyTicket checks a ticket on the cell it names: the signature with this
// cell's own key, the audience and the expiry.
func (c Config) VerifyTicket(bearer string, now time.Time) (Ticket, error) {
	if !c.IsCell() || len(c.Secret) == 0 && len(c.HopKey) == 0 {
		return Ticket{}, errors.New("cell: tickets are off here")
	}
	id, ok := TicketCell(bearer)
	if !ok || id != c.Self {
		return Ticket{}, errors.New("cell: the ticket is for another cell")
	}
	rest := strings.TrimPrefix(bearer, TicketPrefix+id+"_")
	body, sig, ok := strings.Cut(rest, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(sign(c.hopKey(c.Self), "cell-ticket:"+body))) {
		return Ticket{}, errors.New("cell: ticket signature does not hold")
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return Ticket{}, fmt.Errorf("cell: ticket payload: %w", err)
	}
	var claims ticketClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return Ticket{}, fmt.Errorf("cell: ticket payload: %w", err)
	}
	if claims.Cell != c.Self {
		return Ticket{}, errors.New("cell: the ticket is for another cell")
	}
	if now.Unix() > claims.Expires {
		return Ticket{}, errors.New("cell: ticket expired")
	}
	if claims.Project == "" || claims.User == "" {
		return Ticket{}, errors.New("cell: the ticket names no project or person")
	}
	return Ticket{Project: claims.Project, User: claims.User, Expires: time.Unix(claims.Expires, 0)}, nil
}

// TicketReads reports whether a request is one a ticket may make: a read.
// Writes keep going through the control plane, which authorizes the person
// for them; a ticket only says the person may read the project.
func TicketReads(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return true
	case http.MethodPost:
		return strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/query")
	}
	return false
}

// bearerOf is the request's bearer, or "".
func bearerOf(r *http.Request) string {
	b, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(b)
}
