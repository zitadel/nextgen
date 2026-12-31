package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/dialect/compare"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/dialect/pattern"
)

type statementCompiler struct {
	strings.Builder
	args []any
}

// likeEscape follows every LIKE: SQLite has no default escape character, and
// EscapeLikePattern uses backslash.
const likeEscape = ` ESCAPE '\'`

// maxFlatOrTerms is how many terms of an OR are written side by side. SQLite
// parses a flat OR one level deeper per term and refuses an expression more
// than 1000 levels deep.
const maxFlatOrTerms = 100

func (c *statementCompiler) Reset() {
	c.Builder.Reset()
	c.args = nil
}

func compileRead[F ~uint8, T any](c *statementCompiler, stmt string, opt *database.ListOptions[F], schema database.Schema[F, T], conjuncts ...string) error {
	return compileList[F, T](context.Background(), c, stmt, opt, schema, "", "", conjuncts...)
}

// compileList builds a list SELECT with authz EXISTS injection before
// ORDER BY / LIMIT. tableName and resourceIDCol identify the outer resource row
// (e.g. "teams", "id"); empty skips authz (compileRead).
// A non-empty table+column pair is the management-list path and requires
// AuthzListFilterFromContext (#838).
//
// conjuncts are predicates a caller cannot express as a [database.Filter] —
// correlated sub-queries over the same table. Each writes one self-contained
// term and is ANDed into the same WHERE, which keeps the statement a plain
// single-table SELECT the cursor, authz predicate, ORDER BY and LIMIT all
// still apply to.
func compileList[F ~uint8, T any](ctx context.Context, c *statementCompiler, stmt string, opt *database.ListOptions[F], schema database.Schema[F, T], tableName, resourceIDCol string, conjuncts ...string) error {
	c.WriteString(stmt)

	filter, err := pageFilter(opt, schema)
	if err != nil {
		return err
	}
	hasWhere := false
	if filter != nil {
		writeConjunct(c, &hasWhere)
		compileFilter(c, filter, schema)
	}
	for _, conjunct := range conjuncts {
		writeConjunct(c, &hasWhere)
		c.WriteString(conjunct)
	}
	if tableName != "" && resourceIDCol != "" {
		if err := authz.RequireManagementListFilter(ctx); err != nil {
			return err
		}
		maybeWriteAuthzListPredicate(ctx, c, &hasWhere, tableName, resourceIDCol)
	}

	compileOrderBy(c, opt.Pagination.OrderBy, schema)
	compileLimit(c, opt.Pagination.Limit)

	return nil
}

// compileWhereRest finishes a list statement whose WHERE the caller opened
// with a predicate of its own: one that binds arguments, which compileList's
// string conjuncts cannot carry (authz.WriteAuthorizedProjectIDs). It ANDs the
// list filter and the page cursor onto that predicate, then orders and limits,
// as compileList does after its own WHERE.
func compileWhereRest[F ~uint8, T any](c *statementCompiler, opt *database.ListOptions[F], schema database.Schema[F, T]) error {
	filter, err := pageFilter(opt, schema)
	if err != nil {
		return err
	}
	if filter != nil {
		c.WriteString(" AND ")
		compileFilter(c, filter, schema)
	}
	compileOrderBy(c, opt.Pagination.OrderBy, schema)
	compileLimit(c, opt.Pagination.Limit)
	return nil
}

// pageFilter is a list's filter with the page cursor's keyset ANDed after it,
// or nil when there is neither: the one merge compileList and compileWhereRest
// share.
func pageFilter[F ~uint8, T any](opt *database.ListOptions[F], schema database.Schema[F, T]) (database.Filter[F], error) {
	keyset, err := cursorFilter(opt.Pagination, schema)
	if err != nil {
		return nil, err
	}
	if keyset == nil {
		return opt.Filter, nil
	}
	return database.And(opt.Filter, keyset), nil
}

// cursorFilter decodes the page cursor into the keyset comparison that resumes
// the page, or nil when the page starts from the beginning. pageFilter ANDs it
// onto the list's filter.
func cursorFilter[F ~uint8, T any](page database.Page[F], schema database.Schema[F, T]) (database.Filter[F], error) {
	// Before cursor decode, so the first page and cursor pages fail alike (#850).
	if err := schema.EnsureOrderable(page.OrderBy); err != nil {
		return nil, err
	}
	if len(page.Cursor) == 0 {
		return nil, nil
	}
	cursor, err := pagination.CursorFromToken[F](page.Cursor)
	if err != nil {
		return nil, database.ErrInvalidCursor()
	}
	if !cursor.MatchesOrderBy(page.OrderBy) {
		return nil, database.ErrCursorOrderMismatch()
	}
	values, err := schema.CoerceCursorValues(cursor.Columns, cursor.Values)
	if err != nil {
		return nil, database.ErrInvalidCursor().WithParent(err)
	}
	terms := compareTerms(cursor.Columns, values)
	if page.OrderBy.Direction == database.OrderAsc {
		return database.CompareGreater(terms...), nil
	}
	return database.CompareLess(terms...), nil
}

func compareTerms[F ~uint8](columns []database.Column[F], values []any) []database.CompareTerm[F] {
	terms := make([]database.CompareTerm[F], len(columns))
	for i, column := range columns {
		terms[i] = database.Term(column, values[i])
	}
	return terms
}

func compileFilter[F ~uint8, T any](c *statementCompiler, filter database.Filter[F], schema database.Schema[F, T]) {
	if filter == nil {
		return
	}

	switch f := filter.(type) {
	case database.AndFilter[F]:
		compileAndFilter(c, f, schema)
	case database.OrFilter[F]:
		compileOrFilter(c, f, schema)
	case database.NotFilter[F]:
		compileNotFilter(c, f, schema)
	case *database.CompareFilter[F]:
		compileCompareFilter(c, f, schema)
	case *database.StringFilter[F]:
		compileStringFilter(c, f, schema)
	case *database.ArrayContainsFilter[F]:
		compileArrayContainsFilter(c, f, schema)
	case *database.CorrelatedFilter[F]:
		compileCorrelatedFilter(c, f, schema)
	default:
		panic("unknown filter type")
	}
}

func compileAndFilter[F ~uint8, T any](c *statementCompiler, filter database.AndFilter[F], schema database.Schema[F, T]) {
	if len(filter.Filters) == 0 {
		return
	}
	if len(filter.Filters) == 1 {
		compileFilter(c, filter.Filters[0], schema)
		return
	}

	c.WriteString("(")
	for i, child := range filter.Filters {
		if i > 0 {
			c.WriteString(" AND ")
		}
		compileFilter(c, child, schema)
	}
	c.WriteString(")")
}

func compileNotFilter[F ~uint8, T any](c *statementCompiler, filter database.NotFilter[F], schema database.Schema[F, T]) {
	c.WriteString("NOT (")
	compileFilter(c, filter.Filter, schema)
	c.WriteString(")")
}

func compileOrFilter[F ~uint8, T any](c *statementCompiler, filter database.OrFilter[F], schema database.Schema[F, T]) {
	if len(filter.Filters) == 0 {
		return
	}
	if len(filter.Filters) == 1 {
		compileFilter(c, filter.Filters[0], schema)
		return
	}
	if len(filter.Filters) > maxFlatOrTerms {
		// Halving keeps the depth logarithmic. The planner flattens nested ORs
		// again, so the indexes still apply.
		half := len(filter.Filters) / 2
		filter = database.Or[F](database.Or(filter.Filters[:half]...), database.Or(filter.Filters[half:]...))
	}

	c.WriteString("(")
	for i, child := range filter.Filters {
		if i > 0 {
			c.WriteString(" OR ")
		}
		compileFilter(c, child, schema)
	}
	c.WriteString(")")
}

func compileCompareFilter[F ~uint8, T any](c *statementCompiler, filter *database.CompareFilter[F], schema database.Schema[F, T]) {
	if compare.NeedsNullAware(filter, schema) {
		compare.CompileNullAware(c, filter, schema, func(_ compare.Writer, arg any, _ database.Column[F]) {
			writeArg(c, arg)
		})
		return
	}
	if compare.CompileBoolEqual(c, filter, schema) {
		return
	}

	op := compareOpSQL(filter.Op)
	if len(filter.Terms) == 1 {
		c.WriteString(schema.SQLName(filter.Terms[0].Column))
		c.WriteString(op)
		writeArg(c, filter.Terms[0].Value)
		return
	}

	// For multi-term comparisons, use row-value syntax: (a, b) op (?, ?)
	// SQLite supports row-value comparisons since 3.15.0.
	c.WriteString("(")
	for i, term := range filter.Terms {
		if i > 0 {
			c.WriteString(", ")
		}
		c.WriteString(schema.SQLName(term.Column))
	}
	c.WriteString(")")
	c.WriteString(op)
	c.WriteString("(")
	for i, term := range filter.Terms {
		if i > 0 {
			c.WriteString(", ")
		}
		writeArg(c, term.Value)
	}
	c.WriteString(")")
}

func compileCorrelatedFilter[F ~uint8, T any](c *statementCompiler, filter *database.CorrelatedFilter[F], schema database.Schema[F, T]) {
	compare.CompileCorrelated(c, filter, schema, func(_ compare.Writer, arg any, _ database.Column[F]) {
		writeArg(c, arg)
	})
}

// compileArrayContainsFilter for SQLite uses json_each on the stored JSON TEXT column.
// Arrays are stored as JSON TEXT (e.g., ["a","b","c"]).
func compileArrayContainsFilter[F ~uint8, T any](c *statementCompiler, filter *database.ArrayContainsFilter[F], schema database.Schema[F, T]) {
	c.WriteString("EXISTS (SELECT 1 FROM json_each(")
	c.WriteString(schema.SQLName(filter.Column))
	c.WriteString(") WHERE value = ")
	writeArg(c, filter.Value)
	c.WriteString(")")
}

func compareOpSQL(op database.CompareOp) string {
	switch op {
	case database.OpEqual:
		return " = "
	case database.OpGreater:
		return " > "
	case database.OpLess:
		return " < "
	case database.OpGreaterOrEqual:
		return " >= "
	default:
		panic("unknown compare op")
	}
}

func compileStringFilter[F ~uint8, T any](c *statementCompiler, filter *database.StringFilter[F], schema database.Schema[F, T]) {
	col := schema.SQLName(filter.Column)
	switch filter.Match {
	case database.StringMatchEqual:
		if filter.IgnoreCase {
			c.WriteString("LOWER(")
			c.WriteString(col)
			c.WriteString(") = LOWER(")
			writeArg(c, filter.Value)
			c.WriteString(")")
		} else {
			c.WriteString(col)
			c.WriteString(" = ")
			writeArg(c, filter.Value)
		}
	case database.StringMatchStartsWith, database.StringMatchContains, database.StringMatchEndsWith:
		pattern.CompileLikeMatch(c, col, filter.Match, filter.Value, filter.IgnoreCase)
		c.WriteString(likeEscape)
	default:
		panic("unknown string match")
	}
}

func compileOrderBy[F ~uint8, T any](c *statementCompiler, orderBy database.OrderBy[F], schema database.Schema[F, T]) {
	if len(orderBy.Columns) > 0 {
		c.WriteString(" ORDER BY ")
		for i, column := range orderBy.Columns {
			if i > 0 {
				c.WriteString(", ")
			}
			c.WriteString(schema.SQLName(column))
			if orderBy.Direction == database.OrderDesc {
				c.WriteString(" DESC")
			}
			compare.WriteNullsOrder(c, column, orderBy.Direction, schema)
		}
	}
}

func compileLimit(c *statementCompiler, limit uint32) {
	if limit > 0 {
		c.WriteString(" LIMIT ")
		writeArg(c, int64(limit))
	}
}

func (c *statementCompiler) WriteString(s string) {
	c.Builder.WriteString(s)
}

func (c *statementCompiler) WriteArg(arg any) {
	writeArg(c, arg)
}

// writeArg appends a ? placeholder and converts time.Time / time.Duration to
// the integer representations used by SQLite (Unix nanoseconds).
// INTEGER Unix-nanos cover roughly years 1678–2262; a zero time.Time{} passed
// by value stores an overflowed number that round-trips near year 1754 rather
// than a zero instant. Prefer now or *time.Time (nil → SQL NULL).
func writeArg(c *statementCompiler, arg any) {
	switch v := arg.(type) {
	case time.Time:
		c.args = append(c.args, v.UnixNano())
	case *time.Time:
		if v == nil {
			c.args = append(c.args, nil)
		} else {
			c.args = append(c.args, v.UnixNano())
		}
	case time.Duration:
		c.args = append(c.args, v.Nanoseconds())
	default:
		c.args = append(c.args, arg)
	}
	c.Builder.WriteString("?")
}
