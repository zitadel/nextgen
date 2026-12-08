package cell

import (
	"bytes"
	"context"
	"crypto/hmac"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// CreateHeader carries the control plane's word that it creates a project in
// a cell, under the id it reserved in its registry (D94): only the control
// plane places projects, so a cell creates none on anyone else's request,
// and none under an id the control plane did not name.
const CreateHeader = "X-Zitadel-Cell-Create"

const createTTL = 30 * time.Second

// SignCreate is the control plane's CreateHeader value for creating body in
// cellID as projectID, bound to the body and the id and valid for createTTL.
func (c Config) SignCreate(cellID, projectID string, now time.Time, body []byte) (string, error) {
	if len(c.Secret) == 0 || !c.Knows(cellID) {
		return "", errors.New("cell: no hop secret to sign a create for this cell with")
	}
	if !domain.ValidCellSecretProject(projectID) {
		return "", errors.New("cell: a create names a project id")
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	return cellID + "." + projectID + "." + ts + "." + sign(c.hopKey(cellID), createMessage(cellID, projectID, ts, body)), nil
}

func createMessage(cellID, projectID, ts string, body []byte) string {
	return "cell-create:" + cellID + "." + projectID + "." + ts + "." + bodyHash(body)
}

// VerifyCreate reports whether v is the control plane's create for body in
// this cell, and the project id it names.
func (c Config) VerifyCreate(v string, now time.Time, body []byte) (string, error) {
	parts := strings.Split(v, ".")
	if len(parts) != 4 {
		return "", errors.New("cell: malformed create")
	}
	cellID, projectID, ts, sig := parts[0], parts[1], parts[2], parts[3]
	if cellID != c.Self {
		return "", errors.New("cell: the create is for another cell")
	}
	if !domain.ValidCellSecretProject(projectID) {
		return "", errors.New("cell: malformed create")
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return "", errors.New("cell: malformed create")
	}
	if d := now.Sub(time.Unix(unix, 0)); d > createTTL || d < -createTTL {
		return "", errors.New("cell: create expired")
	}
	key := c.hopKey(c.Self)
	if len(key) == 0 {
		return "", errors.New("cell: no hop key")
	}
	if !hmac.Equal([]byte(sig), []byte(sign(key, createMessage(cellID, projectID, ts, body)))) {
		return "", errors.New("cell: create signature does not hold")
	}
	return projectID, nil
}

type createIDKey struct{}

// CreateID is the project id the control plane's signed create names, on a
// cell: the project is created under it, and a create that already did is
// answered again (the control plane retries a create it heard nothing from).
func CreateID(ctx context.Context) string {
	id, _ := ctx.Value(createIDKey{}).(string)
	return id
}

// WithCreateID records the id of the control plane's create.
func WithCreateID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, createIDKey{}, id)
}

// isProjectCreate reports whether r creates a project.
func isProjectCreate(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	p := strings.TrimSuffix(r.URL.Path, "/")
	return p == apiPrefix+"/projects"
}

// admitCreate lets a project create through on a cell only with the control
// plane's CreateHeader for its body; the header goes no further.
func admitCreate(w http.ResponseWriter, r *http.Request, cfg Config) (*http.Request, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		writeError(w, http.StatusRequestEntityTooLarge, "cell.body_too_large", "the request body is too large")
		return nil, false
	}
	projectID, err := cfg.VerifyCreate(r.Header.Get(CreateHeader), time.Now(), body)
	if err != nil {
		writeError(w, http.StatusForbidden, "cell.create_forbidden", "projects are created in a cell by the control plane only")
		return nil, false
	}
	r2 := r.Clone(WithCreateID(r.Context(), projectID))
	r2.Header.Del(CreateHeader)
	r2.Body = io.NopCloser(bytes.NewReader(body))
	r2.ContentLength = int64(len(body))
	return r2, true
}
