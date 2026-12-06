package migration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// A regional table reads a row's region from home_region, a stored computed
// column that maps the region code in the row's id to a region of the
// database (cockroach/place_ids.py). The mapping holds the deployment's
// region names, so it changes when a region is added, renamed, or made
// primary. CockroachDB cannot change the expression of a computed column,
// nor drop the column a table is REGIONAL BY ROW AS. The column is therefore
// replaced: a second column with the new mapping is added, the table is made
// regional by it, and it takes the first one's name. The rows stay; the ones
// whose region changed move.

const (
	regionColumn = "home_region"
	// regionColumnNext is the column with the new mapping until it takes
	// regionColumn's name, regionColumnPrev the one it replaced until that
	// is dropped.
	regionColumnNext = "home_region_next"
	regionColumnPrev = "home_region_prev"
)

// regionMapping is what a region column computes: the region of each code
// read from source, and the region of every other id.
type regionMapping struct {
	source string
	when   map[string]string
	other  string
}

func (m regionMapping) region(code string) string {
	if name, ok := m.when[code]; ok {
		return name
	}
	return m.other
}

// same says whether both mappings place every id alike. A code one of them
// leaves out is placed by its ELSE, so the two need not list the same codes.
func (m regionMapping) same(o regionMapping) bool {
	if m.source != o.source || m.other != o.other {
		return false
	}
	for _, codes := range []map[string]string{m.when, o.when} {
		for code := range codes {
			if m.region(code) != o.region(code) {
				return false
			}
		}
	}
	return true
}

// wantedRegionMapping is the mapping baseline_regional.sql gets for regions
// ([regionalBaseline]): a code without a region maps to the primary region,
// and the first of regionalCodes is the ELSE.
func wantedRegionMapping(source string, regions []cockroachRegion) regionMapping {
	names := map[string]string{}
	for _, r := range regions {
		names[r.code] = r.name
	}
	m := regionMapping{source: source, when: map[string]string{}}
	for i, code := range regionalCodes {
		name, ok := names[code]
		if !ok {
			name = regions[0].name
		}
		if i == 0 {
			m.other = name
			continue
		}
		m.when[code] = name
	}
	return m
}

// definition is the column definition place_ids.py writes for the mapping.
func (m regionMapping) definition() string {
	var b strings.Builder
	fmt.Fprintf(&b, "public.crdb_internal_region NOT NULL AS (CASE substr(%s, length(%s) - 15, 1)", m.source, m.source)
	for _, code := range regionalCodes[1:] {
		fmt.Fprintf(&b, " WHEN '%s' THEN '%s'", code, m.region(code))
	}
	fmt.Fprintf(&b, " ELSE '%s' END::public.crdb_internal_region) STORED", m.other)
	return b.String()
}

// The definition as SHOW CREATE TABLE prints it has type annotations
// ('D':::STRING, 15:::INT8) the baseline does not.
var (
	regionSourceRE = regexp.MustCompile(`AS \(CASE \w+\("?(\w+)"?,`)
	regionWhenRE   = regexp.MustCompile(`WHEN '([^']+)'(?::::[\w.]+)? THEN '([^']+)'`)
	regionElseRE   = regexp.MustCompile(`ELSE '([^']+)'`)
)

// parseRegionMapping reads the mapping from a region column's definition.
func parseRegionMapping(definition string) (regionMapping, error) {
	source := regionSourceRE.FindStringSubmatch(definition)
	other := regionElseRE.FindAllStringSubmatch(definition, -1)
	if source == nil || len(other) != 1 || !strings.Contains(definition, "STORED") {
		return regionMapping{}, fmt.Errorf("not the computed region column the baseline makes: %s", definition)
	}
	m := regionMapping{source: source[1], when: map[string]string{}, other: other[0][1]}
	for _, when := range regionWhenRE.FindAllStringSubmatch(definition, -1) {
		m.when[when[1]] = when[2]
	}
	return m, nil
}

// regionColumnDefinitions returns the definition of the region column of
// each table of a regional baseline.
func regionColumnDefinitions(baseline string) map[string]string {
	defs := map[string]string{}
	for _, stmt := range splitSQL(baseline) {
		name, ok := strings.CutPrefix(stmt, "CREATE TABLE "+SchemaName+".")
		if !ok {
			continue
		}
		name, _, _ = strings.Cut(name, " ")
		if def, ok := parseRegionTable(name, stmt).columns[regionColumn]; ok {
			defs[name] = def
		}
	}
	return defs
}

// regionSources returns the column each table of a regional baseline reads
// its region from: a table the baseline reads from another column than the
// schema does is re-homed by it ([alignCockroachRegionColumns]).
func regionSources(baseline string) map[string]string {
	sources := map[string]string{}
	for table, def := range regionColumnDefinitions(baseline) {
		if m, err := parseRegionMapping(def); err == nil {
			sources[table] = m.source
		}
	}
	return sources
}

// regionTable is what SHOW CREATE TABLE says of a table's region columns.
type regionTable struct {
	name   string
	locked bool
	// rowBy is the column the table is REGIONAL BY ROW AS, "" for any other
	// locality: a regional step may have made the table GLOBAL, and its
	// region column then places nothing.
	rowBy string
	// columns holds the definition of each region column the table has.
	columns map[string]string
}

var (
	regionColumnRE = regexp.MustCompile(`(?m)^\s*"?(` + regionColumn + `|` + regionColumnNext + `|` + regionColumnPrev + `)"? (.+?),?$`)
	regionalByRE   = regexp.MustCompile(`LOCALITY REGIONAL BY ROW AS "?(\w+)"?`)
)

func parseRegionTable(name, create string) regionTable {
	t := regionTable{name: name, columns: map[string]string{}}
	t.locked = strings.Contains(create, "schema_locked = true")
	if by := regionalByRE.FindStringSubmatch(create); by != nil {
		t.rowBy = by[1]
	}
	for _, col := range regionColumnRE.FindAllStringSubmatch(create, -1) {
		t.columns[col[1]] = col[2]
	}
	return t
}

// step returns the next statement that brings the table's region column to
// the mapping of regions, reading the region from source ("" keeps the
// column it reads now), or "" when it is there. One statement at a time,
// each decided from the table as it is: a migration that stopped half way
// goes on from where the table was left, whatever regions it now asks for.
func (t regionTable) step(regions []cockroachRegion, source string) (string, error) {
	home, hasHome := t.columns[regionColumn]
	next, hasNext := t.columns[regionColumnNext]
	_, hasPrev := t.columns[regionColumnPrev]
	if !hasHome {
		home = next
	}
	have, err := parseRegionMapping(home)
	if err != nil {
		return "", err
	}
	if source == "" {
		source = have.source
	}
	want := wantedRegionMapping(source, regions)
	nextWanted := false
	if hasNext {
		m, err := parseRegionMapping(next)
		if err != nil {
			return "", err
		}
		nextWanted = m.same(want)
	}

	table := SchemaName + "." + t.name
	var stmt string
	switch {
	case t.rowBy == regionColumnPrev:
		// No statement here leaves a table so.
		return "", fmt.Errorf("the table is regional by %s", regionColumnPrev)
	case hasPrev:
		// Left by the renames below: nothing reads it any more.
		stmt = "ALTER TABLE " + table + " DROP COLUMN " + regionColumnPrev
	case !hasHome:
		stmt = "ALTER TABLE " + table + " RENAME COLUMN " + regionColumnNext + " TO " + regionColumn
	case !hasNext && have.same(want):
		return "", nil
	case !hasNext:
		stmt = "ALTER TABLE " + table + " ADD COLUMN " + regionColumnNext + " " + want.definition()
	case !nextWanted && t.rowBy != regionColumnNext:
		// Made for other regions than the ones now asked for.
		stmt = "ALTER TABLE " + table + " DROP COLUMN " + regionColumnNext
	case t.rowBy == regionColumn:
		stmt = "ALTER TABLE " + table + " SET LOCALITY REGIONAL BY ROW AS " + regionColumnNext
	default:
		// One statement, so that no query finds the table without a
		// home_region. The server's statements name the column.
		stmt = "ALTER TABLE " + table + " RENAME COLUMN " + regionColumn + " TO " + regionColumnPrev +
			", RENAME COLUMN " + regionColumnNext + " TO " + regionColumn
	}
	if t.locked {
		// As in applyCockroachRegionalSteps: a locked table refuses a
		// locality change, and stays unlocked.
		return "ALTER TABLE " + table + " SET (schema_locked = false)", nil
	}
	return stmt, nil
}

// cockroachRehomeEnv, set to 1, lets a deploy re-home the region columns in
// place when they no longer match the regions asked for. Unset, such a
// deploy fails and changes nothing: a change of regions is an operator's
// step, run once in a quiet window, not something a build discovers.
const cockroachRehomeEnv = "ZITADEL_CRDB_REHOME"

// regionStepLimit bounds the statements one table takes: unlock, add, set
// locality, rename, drop, twice over for a table found half way.
const regionStepLimit = 12

// errNotRegional is a schema none of whose tables has a region column.
var errNotRegional = errors.New("the schema was made without regions, and it is not placed across regions in place: unset " +
	cockroachRegionsEnv + ", or give the deployment a database without the schema")

// alignCockroachRegionColumns brings the region column of every table that
// has one to the mapping of regions, in place, and says whether it changed
// any. A table the baseline reads its region from another column for is
// re-homed by that column too. Every table is read before the first is
// changed, so a schema it cannot read is left as it was. It drops no table and no row; a statement
// CockroachDB refuses fails the migration with the tables done so far in
// place, and the next migration goes on from there.
func alignCockroachRegionColumns(ctx context.Context, db *sql.DB, conn *sql.Conn, regions []cockroachRegion) (changed bool, err error) {
	rows, err := conn.QueryContext(ctx,
		"SELECT DISTINCT table_name FROM information_schema.columns WHERE table_schema = $1 AND column_name IN ($2, $3, $4) ORDER BY table_name",
		SchemaName, regionColumn, regionColumnNext, regionColumnPrev)
	if err != nil {
		return false, fmt.Errorf("list regional tables: %w", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return false, err
		}
		tables = append(tables, name)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, fmt.Errorf("list regional tables: %w", err)
	}
	if len(tables) == 0 {
		return false, errNotRegional
	}
	read := func(name string) (regionTable, error) {
		var create string
		if err := conn.QueryRowContext(ctx, "SELECT create_statement FROM [SHOW CREATE TABLE "+SchemaName+"."+name+"]").Scan(&create); err != nil {
			return regionTable{}, fmt.Errorf("read %s.%s: %w", SchemaName, name, err)
		}
		return parseRegionTable(name, create), nil
	}
	sources := regionSources(regionalBaseline(regions))
	var pending []string
	for _, name := range tables {
		t, err := read(name)
		if err != nil {
			return false, err
		}
		stmt, err := t.step(regions, sources[name])
		if err != nil {
			return false, fmt.Errorf("region column of %s.%s: %w", SchemaName, name, err)
		}
		if stmt != "" {
			pending = append(pending, name)
		}
	}
	if len(pending) > 0 && os.Getenv(cockroachRehomeEnv) != "1" {
		return false, fmt.Errorf("the region columns of %s do not match the regions of %s; nothing was changed. "+
			"Re-homing moves every row of those tables and waits on every SQL pod of every region, so a deploy never does it on its own: "+
			"set %s, or set %s=1 for one deploy to re-home in place",
			strings.Join(pending, ", "), cockroachRegionsEnv, cockroachRegionsEnv, cockroachRehomeEnv)
	}
	for _, name := range pending {
		for n := 0; ; n++ {
			t, err := read(name)
			if err != nil {
				return changed, err
			}
			stmt, err := t.step(regions, sources[name])
			if err != nil {
				return changed, fmt.Errorf("region column of %s.%s: %w", SchemaName, name, err)
			}
			if stmt == "" {
				break
			}
			if n == regionStepLimit {
				return changed, fmt.Errorf("region column of %s.%s did not settle in %d statements; next would be: %s", SchemaName, name, n, stmt)
			}
			if err := execCockroachStep(ctx, db, conn, stmt); err != nil {
				return changed, fmt.Errorf("region column of %s.%s: %w", SchemaName, name, err)
			}
			changed = true
		}
	}
	return changed, nil
}
