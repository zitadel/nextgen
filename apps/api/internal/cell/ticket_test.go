package cell

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTicketIsBoundToCellAndTime(t *testing.T) {
	cp := Config{Secret: []byte("hop-secret"), Cells: []string{"eu1", "us1"}}
	now := time.Unix(1_800_000_000, 0)
	ticket, exp, err := cp.SignTicket("proj_A", "eu1", "user_1", "proj_platform", now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ticket, "zct_eu1_") || exp != now.Add(TicketTTL) {
		t.Fatalf("ticket %q exp %v", ticket, exp)
	}
	if id, ok := TicketCell(ticket); !ok || id != "eu1" {
		t.Fatalf("TicketCell = %q %v", id, ok)
	}
	eu := Config{Secret: []byte("hop-secret"), Self: "eu1"}
	got, err := eu.VerifyTicket(ticket, now.Add(30*time.Second))
	if err != nil || got.Project != "proj_A" || got.User != "user_1" || got.Home != "proj_platform" {
		t.Fatalf("verify = %+v %v", got, err)
	}
	if _, err := eu.VerifyTicket(ticket, now.Add(TicketTTL+time.Second)); err == nil {
		t.Fatal("an expired ticket verified")
	}
	us := Config{Secret: []byte("hop-secret"), Self: "us1"}
	if _, err := us.VerifyTicket(ticket, now); err == nil {
		t.Fatal("another cell accepted the ticket")
	}
	// The cell in clear cannot be swapped: the signature is the cell's own key.
	swapped := "zct_us1_" + strings.TrimPrefix(ticket, "zct_eu1_")
	if _, err := us.VerifyTicket(swapped, now); err == nil {
		t.Fatal("a ticket with a swapped cell verified")
	}
	// A hop is never a ticket.
	hop, err := cp.SignHop("proj_A", "eu1", Person{User: "user_1", Home: "proj_platform"}, RequestBinding("GET", "/", "", nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eu.VerifyTicket(hop, now); err == nil {
		t.Fatal("a hop verified as a ticket")
	}
	tampered := ticket[:len(ticket)-2] + "xx"
	if _, err := eu.VerifyTicket(tampered, now); err == nil {
		t.Fatal("a tampered ticket verified")
	}
}

func TestTicketReadsOnly(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/v1/teams/x", true},
		{"POST", "/api/v1/teams/query", true},
		{"POST", "/api/v1/projects/proj_A/users/query/", true},
		{"POST", "/api/v1/teams", false},
		{"PATCH", "/api/v1/teams/x", false},
		{"DELETE", "/api/v1/teams/x", false},
	} {
		r := httptest.NewRequest(c.method, c.path, nil)
		if got := TicketReads(r); got != c.want {
			t.Errorf("%s %s = %v, want %v", c.method, c.path, got, c.want)
		}
	}
}

func TestTicketPath(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/platform/projects/proj_A/cell_ticket", nil)
	if id, ok := ticketPath(r); !ok || id != "proj_A" {
		t.Fatalf("ticketPath = %q %v", id, ok)
	}
	for _, p := range []string{"/api/v1/platform/projects/proj_A/x/cell_ticket", "/api/v1/projects/proj_A/cell_ticket", "/api/v1/platform/projects/foo/cell_ticket"} {
		if _, ok := ticketPath(httptest.NewRequest("GET", p, nil)); ok {
			t.Errorf("%s matched", p)
		}
	}
	if _, ok := ticketPath(httptest.NewRequest("POST", "/api/v1/platform/projects/proj_A/cell_ticket", nil)); ok {
		t.Error("POST matched")
	}
}

func TestSecretCellNamesTicketCell(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/teams/x", nil)
	r.Header.Set("Authorization", "Bearer zct_us1_abc.def")
	if id, ok := secretCell(r); !ok || id != "us1" {
		t.Fatalf("secretCell = %q %v", id, ok)
	}
}
