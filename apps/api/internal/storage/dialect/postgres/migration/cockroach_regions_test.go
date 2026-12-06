package migration

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/region"
)

var (
	sixRegions = []cockroachRegion{
		{"E", "aws-eu-central-1"}, {"K", "aws-eu-west-2"}, {"D", "aws-eu-west-1"},
		{"N", "aws-us-east-1"}, {"H", "aws-us-east-2"}, {"W", "aws-us-west-2"},
	}
	nineRegions = append(slices.Clone(sixRegions),
		cockroachRegion{"A", "aws-ap-southeast-1"}, cockroachRegion{"J", "aws-ap-southeast-3"}, cockroachRegion{"M", "aws-ap-south-1"})
)

func regionsSpec(regions []cockroachRegion) string {
	var pairs []string
	for _, r := range regions {
		pairs = append(pairs, r.code+"="+r.name)
	}
	return strings.Join(pairs, ",")
}

func TestExistingCockroachSchema(t *testing.T) {
	t.Parallel()
	assert.Equal(t, schemaAbsent, existingCockroachSchema(false, 0))
	assert.Equal(t, schemaUnfinished, existingCockroachSchema(true, 0), "only a baseline that recorded no version starts over")
	for _, versions := range []int{1, 2, 90} {
		assert.Equal(t, schemaKept, existingCockroachSchema(true, versions), "a migrated schema is never dropped")
	}
}

// The Go rendering of a region column is the one place_ids.py wrote into the
// baseline, so a column replaced in place is the column of a fresh schema.
func TestRegionMappingDefinitionIsTheBaselines(t *testing.T) {
	t.Parallel()
	noE := []cockroachRegion{{"N", "us-east"}, {"W", "us-west"}}
	for _, regions := range [][]cockroachRegion{sixRegions, nineRegions, noE} {
		defs := regionColumnDefinitions(regionalBaseline(regions))
		require.Len(t, defs, strings.Count(cockroachRegionalBaseline, "\n    "+regionColumn+" "))
		require.NotEmpty(t, defs)
		for table, def := range defs {
			have, err := parseRegionMapping(def)
			require.NoError(t, err, table)
			want := wantedRegionMapping(have.source, regions)
			assert.True(t, have.same(want), table)
			assert.Equal(t, def, want.definition(), table)
		}
	}
	assert.Equal(t, "project_id", regionSources(regionalBaseline(sixRegions))["resource_scope_index"],
		"a schema's id carries no region code: the scope entry lives with its project")
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestRegionMappingSame(t *testing.T) {
	t.Parallel()
	six := wantedRegionMapping("project_id", sixRegions)
	nine := wantedRegionMapping("project_id", nineRegions)
	assert.False(t, six.same(nine), "A, J and M leave the primary region")
	assert.False(t, nine.same(six))
	assert.Equal(t, "aws-eu-central-1", six.region("A"))
	assert.Equal(t, "aws-ap-southeast-1", nine.region("A"))

	// As a baseline from before the codes A, M and J wrote it: they fell to
	// the ELSE, where the six regions still put them.
	older, err := parseRegionMapping("public.crdb_internal_region NOT NULL AS (CASE substr(project_id, length(project_id) - 15:::INT8, 1:::INT8) " +
		"WHEN 'D':::STRING THEN 'aws-eu-west-1':::STRING WHEN 'K':::STRING THEN 'aws-eu-west-2':::STRING WHEN 'N':::STRING THEN 'aws-us-east-1':::STRING " +
		"WHEN 'H':::STRING THEN 'aws-us-east-2':::STRING WHEN 'W':::STRING THEN 'aws-us-west-2':::STRING ELSE 'aws-eu-central-1':::STRING END::public.crdb_internal_region) STORED")
	require.NoError(t, err)
	assert.True(t, older.same(six))
	assert.True(t, six.same(older))
	assert.False(t, older.same(nine))

	assert.False(t, six.same(wantedRegionMapping("resource_id", sixRegions)))
	primaryMoved := append([]cockroachRegion{sixRegions[3]}, sixRegions...)
	assert.False(t, six.same(wantedRegionMapping("project_id", primaryMoved[:4])), "codes without a region follow the primary")

	for _, def := range []string{
		"public.crdb_internal_region NOT NULL",
		"public.crdb_internal_region NOT NULL DEFAULT 'aws-eu-central-1'",
		"public.crdb_internal_region NOT NULL AS (CASE substr(project_id, 1, 1) WHEN 'D' THEN 'x' END::public.crdb_internal_region) STORED",
	} {
		_, err := parseRegionMapping(def)
		assert.Error(t, err, def)
	}
}

func TestRegionTableStep(t *testing.T) {
	t.Parallel()
	six := wantedRegionMapping("project_id", sixRegions).definition()
	nine := wantedRegionMapping("project_id", nineRegions).definition()
	const table = "ALTER TABLE zitadel_nextgen.tokens "
	swap := table + "RENAME COLUMN home_region TO home_region_prev, RENAME COLUMN home_region_next TO home_region"
	for _, tc := range []struct {
		name    string
		table   regionTable
		want    string
		wantErr bool
	}{
		{name: "in place", table: regionTable{rowBy: "home_region", columns: map[string]string{"home_region": nine}}},
		{name: "in place stays locked", table: regionTable{locked: true, rowBy: "home_region", columns: map[string]string{"home_region": nine}}},
		{
			name:  "unlock before the first change",
			table: regionTable{locked: true, rowBy: "home_region", columns: map[string]string{"home_region": six}},
			want:  table + "SET (schema_locked = false)",
		},
		{
			name:  "add the new column",
			table: regionTable{rowBy: "home_region", columns: map[string]string{"home_region": six}},
			want:  table + "ADD COLUMN home_region_next " + nine,
		},
		{
			name:  "place by the new column",
			table: regionTable{rowBy: "home_region", columns: map[string]string{"home_region": six, "home_region_next": nine}},
			want:  table + "SET LOCALITY REGIONAL BY ROW AS home_region_next",
		},
		{
			name:  "take the name",
			table: regionTable{rowBy: "home_region_next", columns: map[string]string{"home_region": six, "home_region_next": nine}},
			want:  swap,
		},
		{
			name:  "drop the replaced column",
			table: regionTable{rowBy: "home_region", columns: map[string]string{"home_region": nine, "home_region_prev": six}},
			want:  table + "DROP COLUMN home_region_prev",
		},
		{
			name:  "a table a step made global has nothing to place",
			table: regionTable{columns: map[string]string{"home_region": six, "home_region_next": nine}},
			want:  swap,
		},
		{
			name:  "a new column made for other regions is made again",
			table: regionTable{rowBy: "home_region", columns: map[string]string{"home_region": nine, "home_region_next": six}},
			want:  table + "DROP COLUMN home_region_next",
		},
		{
			name:  "a table placed by a column for other regions gets its name back first",
			table: regionTable{rowBy: "home_region_next", columns: map[string]string{"home_region": nine, "home_region_next": six}},
			want:  swap,
		},
		{
			name:  "only the new column",
			table: regionTable{rowBy: "home_region_next", columns: map[string]string{"home_region_next": nine}},
			want:  table + "RENAME COLUMN home_region_next TO home_region",
		},
		{name: "not a computed column", table: regionTable{rowBy: "home_region", columns: map[string]string{"home_region": "public.crdb_internal_region NOT NULL"}}, wantErr: true},
		{name: "no region column", table: regionTable{columns: map[string]string{}}, wantErr: true},
		{name: "placed by the replaced column", table: regionTable{rowBy: "home_region_prev", columns: map[string]string{"home_region": nine, "home_region_prev": six}}, wantErr: true},
	} {
		tc.table.name = "tokens"
		stmt, err := tc.table.step(nineRegions, "")
		if tc.wantErr {
			assert.Error(t, err, tc.name)
			continue
		}
		require.NoError(t, err, tc.name)
		assert.Equal(t, tc.want, stmt, tc.name)
		assert.NotContains(t, stmt, "DROP COLUMN "+regionColumn+" ", tc.name)
		assert.False(t, strings.HasSuffix(stmt, "DROP COLUMN "+regionColumn), tc.name)
	}
}

// A deploy whose regions differ from the schema's fails and changes nothing,
// unless the operator asks for the re-homing.
func TestChangedRegionsFailWithoutRehome(t *testing.T) {
	t.Setenv(cockroachRehomeEnv, "")
	fake := newFakeCockroach(sixRegions)
	before := fake.hash
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(nineRegions))

	_, err := applyCockroachBaseline(t.Context(), db, conn)
	require.ErrorContains(t, err, "nothing was changed")
	require.ErrorContains(t, err, cockroachRehomeEnv)
	fake.assertNothingDropped(t)
	assert.Empty(t, fake.statements("ALTER TABLE"))
	assert.Equal(t, before, fake.hash, "the schema is not recorded as placed")
	assert.Empty(t, fake.addedRegions, "no region is added to a database that serves")
}

// The deploy that lost the preview's data: a schema made for six regions,
// migrated again with nine.
func TestAddingRegionsKeepsTheSchema(t *testing.T) {
	t.Setenv(cockroachRehomeEnv, "1")
	fake := newFakeCockroach(sixRegions)
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(nineRegions))

	rehomed, err := applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	assert.True(t, rehomed)
	fake.assertNothingDropped(t)
	assert.Equal(t, baselineHash(regionalBaseline(nineRegions)), fake.hash)
	assert.Equal(t, []string{"aws-ap-south-1", "aws-ap-southeast-1", "aws-ap-southeast-3"}, fake.addedRegions)
	fresh := regionColumnDefinitions(regionalBaseline(nineRegions))
	require.Len(t, fake.tables, len(fresh))
	for name, table := range fake.tables {
		assert.Equal(t, map[string]string{regionColumn: fresh[name]}, table.columns, name)
		assert.Equal(t, regionColumn, table.rowBy, name)
	}
	assert.Equal(t, []string{
		"ALTER TABLE zitadel_nextgen.tokens SET (schema_locked = false)",
		"ALTER TABLE zitadel_nextgen.tokens ADD COLUMN home_region_next " + fresh["tokens"],
		"ALTER TABLE zitadel_nextgen.tokens SET LOCALITY REGIONAL BY ROW AS home_region_next",
		"ALTER TABLE zitadel_nextgen.tokens RENAME COLUMN home_region TO home_region_prev, RENAME COLUMN home_region_next TO home_region",
		"ALTER TABLE zitadel_nextgen.tokens DROP COLUMN home_region_prev",
	}, fake.statements("ALTER TABLE zitadel_nextgen.tokens "))

	// The next deploy finds the schema where the regions put it.
	fake.execs = nil
	rehomed, err = applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	assert.False(t, rehomed)
	assert.Empty(t, fake.statements("ALTER TABLE"))
	fake.assertNothingDropped(t)
}

func TestChangedBaselineKeepsTheSchema(t *testing.T) {
	fake := newFakeCockroach(sixRegions)
	fake.hash = "the hash of another baseline_regional.sql"
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(sixRegions))

	rehomed, err := applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	assert.False(t, rehomed)
	fake.assertNothingDropped(t)
	assert.Empty(t, fake.statements("ALTER TABLE"))
	assert.Equal(t, baselineHash(regionalBaseline(sixRegions)), fake.hash)

	// Without a recorded hash at all, as well.
	fake.hash = ""
	_, err = applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	fake.assertNothingDropped(t)
}

// A table the baseline now reads its region from another column for, as
// resource_scope_index went from resource_id to project_id, is re-homed in
// place by that column; the regions stay as they were.
func TestChangedRegionSourceRehomesInPlace(t *testing.T) {
	t.Setenv(cockroachRehomeEnv, "1")
	fake := newFakeCockroach(nineRegions)
	fake.hash = "the hash of the baseline before the change"
	before := wantedRegionMapping("resource_id", nineRegions).definition()
	fake.tables["resource_scope_index"].columns = map[string]string{regionColumn: before}
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(nineRegions))

	rehomed, err := applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	assert.True(t, rehomed)
	fake.assertNothingDropped(t)
	after := wantedRegionMapping("project_id", nineRegions).definition()
	assert.Equal(t, map[string]string{regionColumn: after}, fake.tables["resource_scope_index"].columns)
	assert.Equal(t, regionColumn, fake.tables["resource_scope_index"].rowBy)
	assert.Equal(t, []string{
		"ALTER TABLE zitadel_nextgen.resource_scope_index SET (schema_locked = false)",
		"ALTER TABLE zitadel_nextgen.resource_scope_index ADD COLUMN home_region_next " + after,
		"ALTER TABLE zitadel_nextgen.resource_scope_index SET LOCALITY REGIONAL BY ROW AS home_region_next",
		"ALTER TABLE zitadel_nextgen.resource_scope_index RENAME COLUMN home_region TO home_region_prev, RENAME COLUMN home_region_next TO home_region",
		"ALTER TABLE zitadel_nextgen.resource_scope_index DROP COLUMN home_region_prev",
	}, fake.statements("ALTER TABLE zitadel_nextgen.resource_scope_index "))
	assert.Empty(t, fake.statements("ALTER TABLE zitadel_nextgen.tokens "), "every other table is where it was")
	assert.Equal(t, baselineHash(regionalBaseline(nineRegions)), fake.hash)
}

func TestRefusedRegionChangeFailsAndGoesOn(t *testing.T) {
	t.Setenv(cockroachRehomeEnv, "1")
	fake := newFakeCockroach(sixRegions)
	fake.refuse = "ALTER TABLE zitadel_nextgen.sessions SET LOCALITY"
	before := fake.hash
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(nineRegions))

	_, err := applyCockroachBaseline(t.Context(), db, conn)
	require.ErrorContains(t, err, "nothing was dropped")
	require.ErrorContains(t, err, "zitadel_nextgen.sessions")
	fake.assertNothingDropped(t)
	assert.Equal(t, before, fake.hash, "the schema is not recorded as placed")
	assert.Contains(t, fake.tables["sessions"].columns, regionColumnNext)

	fake.refuse = ""
	rehomed, err := applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	assert.True(t, rehomed)
	fake.assertNothingDropped(t)
	fresh := regionColumnDefinitions(regionalBaseline(nineRegions))
	for name, table := range fake.tables {
		assert.Equal(t, map[string]string{regionColumn: fresh[name]}, table.columns, name)
		assert.Equal(t, regionColumn, table.rowBy, name)
	}
}

func TestUnreadableRegionColumnChangesNothing(t *testing.T) {
	t.Setenv(cockroachRehomeEnv, "1")
	fake := newFakeCockroach(sixRegions)
	fake.tables["users"].columns[regionColumn] = "public.crdb_internal_region NOT NULL"
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(nineRegions))

	_, err := applyCockroachBaseline(t.Context(), db, conn)
	require.ErrorContains(t, err, "zitadel_nextgen.users")
	fake.assertNothingDropped(t)
	assert.Empty(t, fake.statements("ALTER TABLE"))
}

func TestSchemaWithoutRegionsIsNotReplaced(t *testing.T) {
	fake := newFakeCockroach(sixRegions)
	fake.tables, fake.hash = map[string]*fakeTable{}, ""
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(sixRegions))

	_, err := applyCockroachBaseline(t.Context(), db, conn)
	require.ErrorIs(t, err, errNotRegional)
	fake.assertNothingDropped(t)

	// Without regions asked for, a migrated schema is left alone as before.
	t.Setenv(cockroachRegionsEnv, "")
	fake.execs = nil
	_, err = applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	assert.Empty(t, fake.execs)
}

func TestUnfinishedBaselineStartsOver(t *testing.T) {
	fake := newFakeCockroach(sixRegions)
	fake.versions, fake.projects = 0, 0
	db := fake.open(t)
	conn := fake.conn(t, db)
	t.Setenv(region.SuperEnv, "")
	t.Setenv(cockroachRegionsEnv, regionsSpec(sixRegions))

	_, err := applyCockroachBaseline(t.Context(), db, conn)
	require.NoError(t, err)
	assert.Equal(t, []string{"DROP SCHEMA zitadel_nextgen CASCADE"}, fake.statements("DROP SCHEMA"))
	assert.NotEmpty(t, fake.statements("CREATE TABLE zitadel_nextgen.users"))
	assert.Positive(t, fake.versions)

	// No versions, but projects: not an unfinished baseline.
	fake.versions, fake.projects, fake.execs = 0, 2, nil
	_, err = applyCockroachBaseline(t.Context(), db, conn)
	require.ErrorContains(t, err, "refusing to drop")
	fake.assertNothingDropped(t)
}

// fakeCockroach answers the statements a CockroachDB migration sends, and
// keeps the region columns of the tables as its ALTER TABLE statements leave
// them. It knows nothing of what CockroachDB accepts beyond what it refuses
// here: a locality change on a locked table, a column that exists, and the
// drop of the column a table is regional by.
type fakeCockroach struct {
	mu           sync.Mutex
	tables       map[string]*fakeTable
	hash         string
	versions     int
	projects     int
	regions      []string
	addedRegions []string
	steps        map[string]bool
	execs        []string
	// refuse fails the statement that starts with it.
	refuse string
}

type fakeTable struct {
	locked  bool
	rowBy   string
	columns map[string]string
}

func newFakeCockroach(regions []cockroachRegion) *fakeCockroach {
	baseline := regionalBaseline(regions)
	f := &fakeCockroach{tables: map[string]*fakeTable{}, hash: baselineHash(baseline), versions: 90, projects: 3, steps: map[string]bool{}}
	for _, r := range regions {
		f.regions = append(f.regions, r.name)
	}
	for name, def := range regionColumnDefinitions(baseline) {
		f.tables[name] = &fakeTable{locked: true, rowBy: regionColumn, columns: map[string]string{regionColumn: def}}
	}
	return f
}

func (f *fakeCockroach) open(t *testing.T) *sql.DB {
	db := sql.OpenDB(f)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func (f *fakeCockroach) conn(t *testing.T, db *sql.DB) *sql.Conn {
	conn, err := db.Conn(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func (f *fakeCockroach) statements(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, stmt := range f.execs {
		if strings.HasPrefix(stmt, prefix) {
			out = append(out, stmt)
		}
	}
	return out
}

// assertNothingDropped fails when a statement dropped the schema, a table,
// or rows of the schema.
func (f *fakeCockroach) assertNothingDropped(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, stmt := range f.execs {
		for _, loss := range []string{"DROP SCHEMA", "DROP TABLE", "DROP DATABASE", "TRUNCATE", "DELETE FROM " + SchemaName, "DROP COLUMN " + regionColumn + " ", "DROP REGION"} {
			assert.NotContains(t, stmt+" ", loss)
		}
		if col, ok := strings.CutPrefix(stmt, "ALTER TABLE "); ok && strings.Contains(col, " DROP COLUMN ") {
			_, col, _ = strings.Cut(col, " DROP COLUMN ")
			assert.Contains(t, []string{regionColumnNext, regionColumnPrev}, col, stmt)
		}
	}
}

func (f *fakeCockroach) Connect(context.Context) (driver.Conn, error) { return fakeConn{f}, nil }
func (f *fakeCockroach) Driver() driver.Driver                        { return nil }

type fakeConn struct{ f *fakeCockroach }

func (fakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not prepared") }
func (fakeConn) Close() error                        { return nil }
func (fakeConn) Begin() (driver.Tx, error)           { return fakeTx{}, nil }

type fakeTx struct{}

func (fakeTx) Commit() error   { return nil }
func (fakeTx) Rollback() error { return nil }

var (
	fakeAlterRE  = regexp.MustCompile(`(?s)^ALTER TABLE zitadel_nextgen\.(\w+) (.*)$`)
	fakeRenameRE = regexp.MustCompile(`RENAME COLUMN (\w+) TO (\w+)`)
)

func (c fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	f := c.f
	f.mu.Lock()
	defer f.mu.Unlock()
	f.execs = append(f.execs, query)
	if f.refuse != "" && strings.HasPrefix(query, f.refuse) {
		return nil, errors.New("refused by the test")
	}
	switch {
	case strings.HasPrefix(query, "UPSERT INTO "+cockroachBaselineTable):
		f.hash = args[0].Value.(string)
	case strings.HasPrefix(query, "INSERT INTO "+SchemaName+".goose_db_version"):
		f.versions++
	case strings.Contains(query, " ADD REGION IF NOT EXISTS "):
		_, name, _ := strings.Cut(query, " ADD REGION IF NOT EXISTS ")
		f.regions = append(f.regions, strings.Trim(name, `"`))
		f.addedRegions = append(f.addedRegions, strings.Trim(name, `"`))
		slices.Sort(f.addedRegions)
	}
	m := fakeAlterRE.FindStringSubmatch(query)
	if m == nil || f.tables[m[1]] == nil {
		return driver.RowsAffected(1), nil
	}
	table, change := f.tables[m[1]], m[2]
	switch {
	case change == "SET (schema_locked = false)":
		table.locked = false
	case strings.HasPrefix(change, "ADD COLUMN "):
		name, def, _ := strings.Cut(strings.TrimPrefix(change, "ADD COLUMN "), " ")
		if _, exists := table.columns[name]; exists {
			return nil, fmt.Errorf("column %q already exists", name)
		}
		table.columns[name] = def
	case strings.HasPrefix(change, "SET LOCALITY REGIONAL BY ROW AS "):
		name := strings.TrimPrefix(change, "SET LOCALITY REGIONAL BY ROW AS ")
		if _, exists := table.columns[name]; !exists || table.locked {
			return nil, fmt.Errorf("cannot set locality by %q", name)
		}
		table.rowBy = name
	case strings.HasPrefix(change, "RENAME COLUMN "):
		for _, r := range fakeRenameRE.FindAllStringSubmatch(change, -1) {
			def, exists := table.columns[r[1]]
			if _, taken := table.columns[r[2]]; !exists || taken {
				return nil, fmt.Errorf("cannot rename %q to %q", r[1], r[2])
			}
			delete(table.columns, r[1])
			table.columns[r[2]] = def
			if table.rowBy == r[1] {
				table.rowBy = r[2]
			}
		}
	case strings.HasPrefix(change, "DROP COLUMN "):
		name := strings.TrimPrefix(change, "DROP COLUMN ")
		if _, exists := table.columns[name]; !exists || table.rowBy == name {
			return nil, fmt.Errorf("cannot drop column %q", name)
		}
		delete(table.columns, name)
	}
	return driver.RowsAffected(0), nil
}

var fakeQuotedRE = regexp.MustCompile(`'[^']*'`)

func (c fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	f := c.f
	f.mu.Lock()
	defer f.mu.Unlock()
	one := func(v ...driver.Value) (driver.Rows, error) { return &fakeRows{rows: [][]driver.Value{v}}, nil }
	switch {
	case query == "SELECT current_database()":
		return one("preview")
	case query == "SHOW session_id":
		return one("session")
	case strings.Contains(query, "SHOW REGIONS FROM DATABASE"):
		rows := &fakeRows{}
		for i, name := range f.regions {
			rows.rows = append(rows.rows, []driver.Value{name, i == 0})
		}
		return rows, nil
	case strings.Contains(query, "FROM pg_tables") && strings.Contains(query, "'goose_db_version'"):
		return one(true)
	case strings.Contains(query, "FROM pg_tables") && strings.Contains(query, "'projects'"):
		return one(true)
	case strings.HasPrefix(query, "SELECT count(*) FROM "+SchemaName+".goose_db_version"):
		return one(int64(f.versions))
	case query == "SELECT EXISTS (SELECT 1 FROM "+SchemaName+".projects)":
		return one(f.projects > 0)
	case strings.HasPrefix(query, "SELECT hash FROM "+cockroachBaselineTable):
		if f.hash == "" {
			return &fakeRows{}, nil
		}
		return one(f.hash)
	case strings.Contains(query, "FROM information_schema.columns"):
		rows := &fakeRows{}
		for name := range f.tables {
			rows.rows = append(rows.rows, []driver.Value{name})
		}
		slices.SortFunc(rows.rows, func(a, b []driver.Value) int { return strings.Compare(a[0].(string), b[0].(string)) })
		return rows, nil
	case strings.HasPrefix(query, "SELECT create_statement FROM [SHOW CREATE TABLE "+SchemaName+"."):
		name := strings.TrimSuffix(strings.TrimPrefix(query, "SELECT create_statement FROM [SHOW CREATE TABLE "+SchemaName+"."), "]")
		table := f.tables[name]
		if table == nil {
			return nil, fmt.Errorf("relation %q does not exist", name)
		}
		// As CockroachDB prints it: constants with their types.
		var b strings.Builder
		fmt.Fprintf(&b, "CREATE TABLE %s.%s (\n\tproject_id STRING NOT NULL,\n\tid STRING NOT NULL,\n", SchemaName, name)
		cols := make([]string, 0, len(table.columns))
		for col := range table.columns {
			cols = append(cols, col)
		}
		slices.Sort(cols)
		for _, col := range cols {
			def := fakeQuotedRE.ReplaceAllString(table.columns[col], "$0:::STRING")
			def = strings.ReplaceAll(def, " - 15, 1)", " - 15:::INT8, 1:::INT8)")
			fmt.Fprintf(&b, "\t%s %s,\n", col, def)
		}
		fmt.Fprintf(&b, "\tCONSTRAINT %s_pkey PRIMARY KEY (project_id ASC, id ASC)\n)", name)
		if table.locked {
			b.WriteString(" WITH (schema_locked = true)")
		}
		if table.rowBy != "" {
			b.WriteString(" LOCALITY REGIONAL BY ROW AS " + table.rowBy + ";")
		} else {
			b.WriteString(" LOCALITY GLOBAL;")
		}
		return one(b.String())
	}
	return nil, fmt.Errorf("the fake does not know %s", query)
}

type fakeRows struct {
	rows [][]driver.Value
	next int
}

func (r *fakeRows) Columns() []string {
	if len(r.rows) == 0 {
		return []string{"column"}
	}
	return make([]string, len(r.rows[0]))
}
func (r *fakeRows) Close() error { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.next == len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.next])
	r.next++
	return nil
}
