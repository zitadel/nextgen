package cell

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestControlPlaneAnswersClaimsOnlyForACellsOwnProjects: a claim question is
// signed for claims (a Check bearer is no claim bearer) and names a project
// the directory places in the asking cell.
func TestControlPlaneAnswersClaimsOnlyForACellsOwnProjects(t *testing.T) {
	dir := &Directory{}
	far := time.Now().Add(time.Hour)
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: far})
	dir.cache.Store("proj_us", dirEntry{cell: "us1", until: far})
	cp := &controlPlane{cfg: Config{Secret: []byte("hop-secret"), Cells: []string{"eu1", "us1"}}, dir: dir}
	var asked []ClaimQuestion
	SetClaimAnswerer(func(_ context.Context, q ClaimQuestion) (int, []byte) {
		asked = append(asked, q)
		return http.StatusOK, []byte(`{"init":{}}`)
	})
	t.Cleanup(func() { SetClaimAnswerer(nil) })
	eu := Config{Self: "eu1", Secret: []byte("hop-secret")}

	ask := func(q ClaimQuestion, sign func([]byte) (string, error)) int {
		body, _ := json.Marshal(q)
		bearer, err := sign(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, ClaimPath, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		cp.ServeHTTP(rec, req)
		return rec.Code
	}
	asClaim := func(b []byte) (string, error) { return eu.signAsk(claimPurpose, time.Now(), b) }
	asOther := func(b []byte) (string, error) { return eu.signAsk("cell-other:", time.Now(), b) }

	if code := ask(ClaimQuestion{Op: "init", ProjectID: "proj_eu", SecretHash: "h"}, asClaim); code != http.StatusOK {
		t.Fatalf("own project = %d", code)
	}
	if code := ask(ClaimQuestion{Op: "init", ProjectID: "proj_us", SecretHash: "h"}, asClaim); code != http.StatusForbidden {
		t.Fatalf("another cell's project = %d", code)
	}
	if code := ask(ClaimQuestion{Op: "init", ProjectID: "proj_eu", SecretHash: "h"}, asOther); code != http.StatusUnauthorized {
		t.Fatalf("a bearer for another purpose on a claim = %d", code)
	}
	if code := ask(ClaimQuestion{Op: "complete", ProjectID: "proj_eu", SecretHash: "h"}, asClaim); code != http.StatusBadRequest {
		t.Fatalf("completing from a cell = %d", code)
	}
	if len(asked) != 1 || asked[0].ProjectID != "proj_eu" {
		t.Fatalf("answered %+v", asked)
	}
}
