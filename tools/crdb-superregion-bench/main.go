package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ctx = context.Background()

// regions: crdb name -> id prefix char and short label
var regions = []struct{ name, pre, short string }{
	{"aws-eu-central-1", "f", "fra"}, {"aws-eu-west-1", "d", "dub"}, {"aws-eu-west-2", "l", "lhr"},
	{"aws-us-east-1", "i", "iad"}, {"aws-us-east-2", "c", "cmh"}, {"aws-us-west-2", "p", "pdx"},
	{"aws-ap-southeast-1", "s", "sin"}, {"aws-ap-south-1", "b", "bom"}, {"aws-ap-southeast-3", "j", "cgk"},
}

func dsn(region string) string {
	u, err := url.Parse(os.Getenv("CRDB_URL"))
	if err != nil {
		panic(err)
	}
	if region != "" {
		h := u.Hostname()
		parts := strings.SplitN(h, ".", 3) // cluster, j77, cockroachlabs.cloud
		u.Host = parts[0] + "." + parts[1] + "." + region + "." + parts[2] + ":" + u.Port()
	}
	u.Path = "/" + db
	q := u.Query()
	if q.Get("sslmode") == "" {
		q.Set("sslmode", "require")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

var db = "defaultdb"

func conn(region string) *pgx.Conn {
	c, err := pgx.Connect(ctx, dsn(region))
	if err != nil {
		panic(fmt.Sprintf("%s: %v", region, err))
	}
	return c
}

func rows(c *pgx.Conn, q string) {
	r, err := c.Query(ctx, q, pgx.QueryExecModeSimpleProtocol)
	if err != nil {
		fmt.Println("ERR", q, err)
		return
	}
	defer r.Close()
	for r.Next() {
		v, _ := r.Values()
		fmt.Println(v...)
	}
	if r.Err() != nil {
		fmt.Println("ERR", q, r.Err())
	}
}

func exec(c *pgx.Conn, q string) error {
	_, err := c.Exec(ctx, q, pgx.QueryExecModeSimpleProtocol)
	if err != nil {
		fmt.Println("ERR", q, "->", err)
	} else {
		fmt.Println("OK ", q)
	}
	return err
}

// serverMs returns service latency of the last statement on this connection.
func serverMs(c *pgx.Conn) float64 {
	var s string
	// v26.2 rejects SHOW LAST QUERY STATISTICS as a statement source
	// ([SHOW ...] in FROM), so run it directly.
	if err := c.QueryRow(ctx, "SHOW LAST QUERY STATISTICS RETURNING service_latency", pgx.QueryExecModeSimpleProtocol).Scan(&s); err != nil {
		return -1
	}
	d, err := time.ParseDuration(strings.Replace(s, ":", "h", 1)) // fallback below
	if err == nil {
		return float64(d.Microseconds()) / 1000
	}
	// format HH:MM:SS.ffffff
	var h, m int
	var sec float64
	fmt.Sscanf(s, "%d:%d:%f", &h, &m, &sec)
	return (float64(h*3600+m*60) + sec) * 1000
}

func p(v []float64, q float64) float64 {
	sort.Float64s(v)
	return v[int(q*float64(len(v)-1))]
}

func st(v []float64) string { return fmt.Sprintf("p50=%6.1f p90=%6.1f", p(v, .5), p(v, .9)) }

const iters = 15

func measure(c *pgx.Conn, q string, args func() []any) string {
	var v []float64
	for i := 0; i < iters+3; i++ {
		if _, err := c.Exec(ctx, q, append([]any{pgx.QueryExecModeSimpleProtocol}, args()...)...); err != nil {
			return "ERR " + err.Error()
		}
		if i >= 3 {
			v = append(v, serverMs(c))
		}
	}
	return st(v)
}

func rtt(c *pgx.Conn) float64 {
	var v []float64
	for i := 0; i < 9; i++ {
		t := time.Now()
		c.Exec(ctx, "SELECT 1", pgx.QueryExecModeSimpleProtocol)
		v = append(v, float64(time.Since(t).Microseconds())/1000)
	}
	return p(v, .5)
}

func main() {
	switch os.Args[1] {
	case "probe":
		c := conn("")
		rows(c, "SELECT version()")
		rows(c, "SHOW REGIONS FROM CLUSTER")
		rows(c, "SELECT gateway_region()")
		rows(c, "SHOW GRANTS ON ROLE FOR claude")
		c.Close(ctx)
		for _, r := range regions {
			u, _ := url.Parse(dsn(r.name))
			h, err := net.LookupHost(u.Hostname())
			if err != nil {
				fmt.Println(r.name, "DNS ERR", err)
				continue
			}
			rc, err := pgx.Connect(ctx, dsn(r.name))
			if err != nil {
				fmt.Println(r.name, h, "CONNECT ERR", err)
				continue
			}
			var g string
			rc.QueryRow(ctx, "SELECT gateway_region()").Scan(&g)
			fmt.Printf("%s -> gateway %s, client rtt %.1f ms\n", r.name, g, rtt(rc))
			rc.Close(ctx)
		}
	case "sql": // run statements in one session, against db given by DB env
		if os.Getenv("DB") != "" {
			db = os.Getenv("DB")
		}
		c := conn("")
		for _, q := range os.Args[2:] {
			if strings.HasPrefix(q, "?") {
				rows(c, q[1:])
			} else {
				exec(c, q)
			}
		}
	case "check":
		c := conn("")
		ok, why := conformant(c, os.Args[2])
		fmt.Println(ok, why)
	case "all":
		all()
	case "bench":
		benchMain()
	}
}

func benchMain() {
	{
		{
			db = "sr"
			label := os.Args[2]
			homes := regions
			if len(os.Args) > 3 {
				homes = nil
				for _, r := range regions {
					if strings.Contains(os.Args[3], r.short) {
						homes = append(homes, r)
					}
				}
			}
			for _, h := range homes {
				c := conn(h.name)
				var id string
				if err := c.QueryRow(ctx, "SELECT id FROM users WHERE id LIKE $1 LIMIT 1", h.pre+"%").Scan(&id); err != nil {
					fmt.Println("no row for", h.short, err)
					continue
				}
				ins := measure(c, "INSERT INTO users (id,email,data) VALUES ($1,$2,'x')", func() []any { return []any{h.pre + uuid.NewString(), uuid.NewString()} })
				upd := measure(c, "UPDATE users SET data=$2 WHERE id=$1", func() []any { return []any{id, time.Now().String()} })
				sel := measure(c, "SELECT data FROM users WHERE id=$1", func() []any { return []any{id} })
				// 3-statement txn in one client round trip: wall minus client RTT
				base := rtt(c)
				var tv []float64
				for i := 0; i < iters+3; i++ {
					q := fmt.Sprintf("BEGIN; SELECT data FROM users WHERE id='%s'; UPDATE users SET data='t' WHERE id='%s'; INSERT INTO sessions (id,user_id) VALUES ('%s','%s'); COMMIT", id, id, h.pre+uuid.NewString(), id)
					t := time.Now()
					if _, err := c.Exec(ctx, q, pgx.QueryExecModeSimpleProtocol); err != nil {
						fmt.Println("txn err", err)
						break
					}
					if i >= 3 {
						tv = append(tv, float64(time.Since(t).Microseconds())/1000-base)
					}
				}
				txn := "n/a"
				if len(tv) > 0 {
					txn = st(tv)
				}
				fmt.Printf("%s home=%s local-gw | insert %s | update %s | 3-stmt txn %s | select %s\n", label, h.short, ins, upd, txn, sel)
				c.Close(ctx)
				for _, g := range regions {
					if g == h || !strings.Contains(os.Getenv("REMOTE_GW"), g.short) {
						continue
					}
					rc := conn(g.name)
					fr := measure(rc, "SELECT data FROM users AS OF SYSTEM TIME follower_read_timestamp() WHERE id=$1", func() []any { return []any{id} })
					cr := measure(rc, "SELECT data FROM users WHERE id=$1", func() []any { return []any{id} })
					ri := measure(rc, "INSERT INTO users (id,email,data) VALUES ($1,$2,'x')", func() []any { return []any{h.pre + uuid.NewString(), uuid.NewString()} })
					fmt.Printf("%s home=%s gw=%s | follower-read %s | consistent-read %s | insert %s\n", label, h.short, g.short, fr, cr, ri)
					rc.Close(ctx)
				}
			}
			for _, g := range []string{"aws-eu-central-1", "aws-us-east-1"} {
				c := conn(g)
				w := measure(c, "UPSERT INTO config (k,v) VALUES ($1,$2)", func() []any { return []any{"k-" + g, time.Now().String()} })
				r := measure(c, "SELECT v FROM config WHERE k='seed'", func() []any { return nil })
				fmt.Printf("%s GLOBAL gw=%s | write %s | read %s\n", label, g, w, r)
				c.Close(ctx)
			}
		}
	}
}

var super = map[string]string{"fra": "eu", "dub": "eu", "lhr": "eu", "iad": "us", "cmh": "us", "pdx": "us", "sin": "ap", "bom": "ap", "cgk": "ap"}

func shortOf(loc string) string {
	for _, kv := range strings.Split(loc, ",") {
		if strings.HasPrefix(kv, "region=") {
			for _, r := range regions {
				if r.name == strings.TrimPrefix(kv, "region=") {
					return r.short
				}
			}
		}
	}
	return "?"
}

// conformant checks partition placement for users and sessions.
func conformant(c *pgx.Conn, mode string) (bool, string) {
	bad := []string{}
	for _, idx := range []string{"users@users_pkey", "sessions@sessions_pkey"} {
		r, err := c.Query(ctx, "SELECT start_key, lease_holder_locality, replicas, replica_localities, voting_replicas, non_voting_replicas FROM [SHOW RANGES FROM INDEX sr."+idx+" WITH DETAILS]", pgx.QueryExecModeSimpleProtocol)
		if err != nil {
			return false, "SHOW RANGES not available: " + err.Error()
		}
		for r.Next() {
			var sk string
			var lhp *string
			var reps, vot, nv []int64
			var locs []string
			if err := r.Scan(&sk, &lhp, &reps, &locs, &vot, &nv); err != nil {
				r.Close()
				return false, "scan: " + err.Error()
			}
			if strings.Contains(sk, "PrefixEnd") || strings.Contains(sk, "TableMin") || strings.Contains(sk, "before") || strings.Contains(sk, "after") {
				continue
			}
			loc := map[int64]string{}
			for i, id := range reps {
				if i < len(locs) {
					loc[id] = shortOf(locs[i])
				}
			}
			lh := ""
			if lhp != nil {
				lh = *lhp
			}
			home := shortOf(lh)
			var vs, ns []string
			cnt := map[string]int{}
			for _, v := range vot {
				vs = append(vs, loc[v])
				cnt[loc[v]]++
			}
			for _, v := range nv {
				ns = append(ns, loc[v])
			}
			inSup := func(xs []string) bool {
				for _, x := range xs {
					if super[x] != super[home] {
						return false
					}
				}
				return true
			}
			ok := false
			switch mode {
			case "restricted":
				ok = len(vs) == 3 && cnt[home] == 3 && len(ns) == 0
			case "sr-zone":
				ok = len(vs) == 3 && cnt[home] == 3 && inSup(ns) && len(ns) == 2
			case "sr-region":
				ok = len(vs) == 5 && cnt[home] == 2 && inSup(vs) && inSup(ns)
			}
			sort.Strings(vs)
			sort.Strings(ns)
			line := fmt.Sprintf("%s %s lh=%s voters=%v nonvoters=%v", idx, sk, home, vs, ns)
			if !ok {
				bad = append(bad, line)
			}
		}
		r.Close()
	}
	if len(bad) == 0 {
		return true, ""
	}
	return false, strings.Join(bad, "\n")
}

func waitFor(mode string) {
	c := conn("")
	defer c.Close(ctx)
	t0 := time.Now()
	for {
		ok, why := conformant(c, mode)
		if ok {
			fmt.Printf("placement %s conformant after %s\n", mode, time.Since(t0).Round(time.Second))
			return
		}
		if strings.HasPrefix(why, "SHOW RANGES not available") {
			fmt.Println(why, "-> sleeping 5 minutes instead")
			time.Sleep(5 * time.Minute)
			return
		}
		if time.Since(t0) > 40*time.Minute {
			fmt.Printf("placement %s NOT conformant after 40 min:\n%s\n", mode, why)
			return
		}
		time.Sleep(20 * time.Second)
	}
}

func run(stmts ...string) {
	c := conn("")
	defer c.Close(ctx)
	for _, q := range stmts {
		if strings.HasPrefix(q, "?") {
			rows(c, q[1:])
		} else {
			exec(c, q)
		}
	}
}

const regionExpr = `CASE substr(id,1,1) WHEN 'f' THEN 'aws-eu-central-1' WHEN 'd' THEN 'aws-eu-west-1' WHEN 'l' THEN 'aws-eu-west-2' WHEN 'i' THEN 'aws-us-east-1' WHEN 'c' THEN 'aws-us-east-2' WHEN 'p' THEN 'aws-us-west-2' WHEN 's' THEN 'aws-ap-southeast-1' WHEN 'b' THEN 'aws-ap-south-1' ELSE 'aws-ap-southeast-3' END`

func all() {
	os.Setenv("REMOTE_GW", "fra,iad,sin")
	run("SET enable_multiregion_placement_policy = on", "SET enable_super_regions = on",
		"DROP DATABASE IF EXISTS sr CASCADE",
		`CREATE DATABASE sr PRIMARY REGION "aws-eu-central-1" REGIONS "aws-eu-west-1","aws-eu-west-2","aws-us-east-1","aws-us-east-2","aws-us-west-2","aws-ap-southeast-1","aws-ap-south-1","aws-ap-southeast-3"`,
		"ALTER DATABASE sr PLACEMENT RESTRICTED",
		"CREATE TABLE sr.users (id STRING NOT NULL PRIMARY KEY, email STRING, data STRING, crdb_region sr.public.crdb_internal_region NOT VISIBLE NOT NULL AS ("+regionExpr+") STORED) LOCALITY REGIONAL BY ROW",
		"CREATE TABLE sr.sessions (id STRING NOT NULL PRIMARY KEY, user_id STRING, crdb_region sr.public.crdb_internal_region NOT VISIBLE NOT NULL AS ("+regionExpr+") STORED) LOCALITY REGIONAL BY ROW",
		"CREATE TABLE sr.config (k STRING PRIMARY KEY, v STRING) LOCALITY GLOBAL",
		"INSERT INTO sr.config VALUES ('seed','x')",
		"INSERT INTO sr.users (id,email,data) SELECT r || gen_random_uuid()::STRING, gen_random_uuid()::STRING, 'x' FROM unnest(ARRAY['f','d','l','i','c','p','s','b','j']) AS r, generate_series(1,20)",
		"INSERT INTO sr.sessions (id,user_id) SELECT r || gen_random_uuid()::STRING, 'x' FROM unnest(ARRAY['f','d','l','i','c','p','s','b','j']) AS r, generate_series(1,5)",
		"?SHOW CREATE DATABASE sr")
	waitFor("restricted")
	benchAll("A-today")
	run("SET enable_multiregion_placement_policy = on", "SET enable_super_regions = on",
		"ALTER DATABASE sr PLACEMENT DEFAULT",
		`ALTER DATABASE sr ADD SUPER REGION eu VALUES "aws-eu-central-1","aws-eu-west-1","aws-eu-west-2"`,
		`ALTER DATABASE sr ADD SUPER REGION us VALUES "aws-us-east-1","aws-us-east-2","aws-us-west-2"`,
		`ALTER DATABASE sr ADD SUPER REGION ap VALUES "aws-ap-southeast-1","aws-ap-south-1","aws-ap-southeast-3"`,
		"?SHOW SUPER REGIONS FROM DATABASE sr")
	waitFor("sr-zone")
	benchAll("B-super-zone")
	run("ALTER DATABASE sr SURVIVE REGION FAILURE", "?SHOW CREATE DATABASE sr")
	waitFor("sr-region")
	benchAll("C-super-region")
	// cross-jurisdiction copy for one sessions partition (token/session follower reads)
	run("SET override_multi_region_zone_config = true",
		`ALTER PARTITION "aws-eu-central-1" OF INDEX sr.sessions@sessions_pkey CONFIGURE ZONE USING num_replicas = 7, constraints = '{"+region=aws-eu-central-1": 2, "+region=aws-eu-west-1": 2, "+region=aws-eu-west-2": 1, "+region=aws-us-east-1": 1, "+region=aws-ap-southeast-1": 1}', voter_constraints = '{"+region=aws-eu-central-1": 2, "+region=aws-eu-west-1": 2, "+region=aws-eu-west-2": 1}'`)
	time.Sleep(4 * time.Minute)
	for _, g := range []string{"aws-us-east-1", "aws-ap-southeast-1"} {
		c := conn(g)
		c.Exec(ctx, "USE sr", pgx.QueryExecModeSimpleProtocol)
		var id string
		c.QueryRow(ctx, "SELECT id FROM sr.sessions WHERE id LIKE 'f%' LIMIT 1").Scan(&id)
		fmt.Printf("EU session follower read from %s: %s\n", g, measure(c, "SELECT user_id FROM sr.sessions AS OF SYSTEM TIME follower_read_timestamp() WHERE id=$1", func() []any { return []any{id} }))
		c.Close(ctx)
	}
}

func benchAll(label string) {
	os.Args = []string{os.Args[0], "bench", label}
	benchMain()
}
