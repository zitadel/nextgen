package cell

import (
	"bytes"
	"crypto/hmac"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CreateHeader carries the control plane's word that it creates a project in
// a cell: only the control plane places projects (it writes the directory and
// the owner's stub), so a cell creates none on anyone else's request.
const CreateHeader = "X-Zitadel-Cell-Create"

const createTTL = 30 * time.Second

// SignCreate is the control plane's CreateHeader value for creating body in
// cellID, bound to the body and valid for createTTL.
func (c Config) SignCreate(cellID string, now time.Time, body []byte) (string, error) {
	if len(c.Secret) == 0 || !c.Knows(cellID) {
		return "", errors.New("cell: no hop secret to sign a create for this cell with")
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	return cellID + "." + ts + "." + sign(c.hopKey(cellID), "cell-create:"+cellID+"."+ts+"."+bodyHash(body)), nil
}

// VerifyCreate reports whether v is the control plane's create for body in
// this cell.
func (c Config) VerifyCreate(v string, now time.Time, body []byte) error {
	cellID, rest, ok := strings.Cut(v, ".")
	if !ok || cellID != c.Self {
		return errors.New("cell: the create is for another cell")
	}
	ts, sig, ok := strings.Cut(rest, ".")
	if !ok {
		return errors.New("cell: malformed create")
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return errors.New("cell: malformed create")
	}
	if d := now.Sub(time.Unix(unix, 0)); d > createTTL || d < -createTTL {
		return errors.New("cell: create expired")
	}
	key := c.hopKey(c.Self)
	if len(key) == 0 {
		return errors.New("cell: no hop key")
	}
	if !hmac.Equal([]byte(sig), []byte(sign(key, "cell-create:"+cellID+"."+ts+"."+bodyHash(body)))) {
		return errors.New("cell: create signature does not hold")
	}
	return nil
}

// isProjectCreate reports whether r creates a project.
func isProjectCreate(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	p := strings.TrimSuffix(r.URL.Path, "/")
	return p == apiPrefix+"/projects" || p == apiPrefix+"/platform/projects"
}

// admitCreate lets a project create through on a cell only with the control
// plane's CreateHeader for its body; the header goes no further.
func admitCreate(w http.ResponseWriter, r *http.Request, cfg Config) (*http.Request, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		writeError(w, http.StatusRequestEntityTooLarge, "cell.body_too_large", "the request body is too large")
		return nil, false
	}
	if err := cfg.VerifyCreate(r.Header.Get(CreateHeader), time.Now(), body); err != nil {
		writeError(w, http.StatusForbidden, "cell.create_forbidden", "projects are created in a cell by the control plane only")
		return nil, false
	}
	r2 := r.Clone(r.Context())
	r2.Header.Del(CreateHeader)
	r2.Body = io.NopCloser(bytes.NewReader(body))
	r2.ContentLength = int64(len(body))
	return r2, true
}
