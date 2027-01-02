package authspec_test

import (
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

// expiring is a login whose access token is due for a renewal.
func expiring(t *testing.T, opts ...auth.ZitadelOption) (app, *faults) {
	t.Helper()
	f := &faults{}
	a := newApp(t, "short", append(opts, f.option())...)
	a.protect()
	if _, body := a.get(t, "/orders"); body != "ada" {
		t.Fatal(body)
	}
	return a, f
}

func TestRenewsOnceForParallelRequests(t *testing.T) {
	t.Parallel()
	a, f := expiring(t)
	old := a.cookies(t)
	f.renewals.Store(0)
	var all sync.WaitGroup
	statuses := make([]int, 5)
	for i := range statuses {
		all.Go(func() {
			r, err := http.NewRequest(http.MethodGet, a.url+"/orders", nil)
			if err != nil {
				return
			}
			r.Header.Set("Accept", "text/html")
			for _, c := range old {
				r.AddCookie(c)
			}
			res, err := http.DefaultClient.Do(r)
			if err != nil {
				return
			}
			_ = res.Body.Close()
			statuses[i] = res.StatusCode
		})
	}
	all.Wait()
	for _, status := range statuses {
		if status != http.StatusOK {
			t.Fatal(statuses)
		}
	}
	if got := f.renewals.Load(); got != 1 {
		t.Fatal("renewals", got)
	}
}

func TestARefusedRenewalEndsAStoredSession(t *testing.T) {
	t.Parallel()
	seal, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{seal})
	if err != nil {
		t.Fatal(err)
	}
	lifetime := config.ZitadelLifetime{Idle: time.Hour, Max: 2 * time.Hour}
	source, err := session.NewStored(session.NewMemoryStore(), sealer, lifetime, time.Now, session.Insecure())
	if err != nil {
		t.Fatal(err)
	}
	a, f := expiring(t, auth.WithSessionSource(source))
	f.refuse.Store(true)
	if res := a.send(t, http.MethodGet, "/orders", a.cookies(t)); res.StatusCode != http.StatusFound {
		t.Fatal(res.StatusCode)
	}
}

func TestKeepsACookieSessionWhileItsRefusedTokenStillLasts(t *testing.T) {
	t.Parallel()
	a, f := expiring(t)
	f.refuse.Store(true)
	if res := a.send(t, http.MethodGet, "/orders", a.cookies(t)); res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode)
	}
}

func TestEndsACookieSessionThatCannotBeRenewedAMinuteAfterItsTokenExpired(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a, f := expiring(t, auth.WithClock(clock.Now))
	f.refuse.Store(true)
	clock.Advance(2 * time.Minute)
	if res := a.send(t, http.MethodGet, "/orders", a.cookies(t)); res.StatusCode != http.StatusFound {
		t.Fatal(res.StatusCode)
	}
}

func TestKeepsTheSessionWhenTheServerCannotBeReached(t *testing.T) {
	t.Parallel()
	a, f := expiring(t)
	f.down.Store(true)
	if res := a.send(t, http.MethodGet, "/orders", a.cookies(t)); res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode)
	}
	f.down.Store(false)
	if res, body := a.get(t, "/orders"); res.StatusCode != http.StatusOK || body != "ada" {
		t.Fatal(res.StatusCode, body)
	}
}

func TestKeepsATokenThatIsNotDue(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	a.protect()
	if _, body := a.get(t, "/orders"); body != "ada" {
		t.Fatal(body)
	}
	before := a.cookies(t)
	f.renewals.Store(0)
	a.get(t, "/orders")
	if got := f.renewals.Load(); got != 0 {
		t.Fatal("renewals", got)
	}
	if after := a.cookies(t); !slices.EqualFunc(before, after, func(x, y *http.Cookie) bool { return x.Name == y.Name && x.Value == y.Value }) {
		t.Fatal("cookies changed")
	}
}

func TestRenewsATokenThatIsDue(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a, f := expiring(t, auth.WithClock(clock.Now))
	f.renewals.Store(0)
	clock.Advance(25 * time.Second)
	if res, body := a.get(t, "/orders"); res.StatusCode != http.StatusOK || body != "ada" {
		t.Fatal(res.StatusCode, body)
	}
	if got := f.renewals.Load(); got != 1 {
		t.Fatal("renewals", got)
	}
}

func TestAnswers503DuringAnOutageAfterTheTokenExpired(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a, f := expiring(t, auth.WithClock(clock.Now))
	clock.Advance(25 * time.Second)
	f.down.Store(true)
	if res := a.send(t, http.MethodGet, "/orders", a.cookies(t)); res.StatusCode != http.StatusServiceUnavailable {
		t.Fatal(res.StatusCode)
	}
}

func TestAsksToTryAgainInTheMinuteAfterARefusedTokenExpired(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a, f := expiring(t, auth.WithClock(clock.Now))
	clock.Advance(26 * time.Second)
	f.refuse.Store(true)
	if res := a.send(t, http.MethodGet, "/orders", a.cookies(t)); res.StatusCode != http.StatusServiceUnavailable {
		t.Fatal(res.StatusCode)
	}
}
