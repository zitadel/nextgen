package events

import (
	"cmp"
	"context"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
)

// ListFunc is a dialect's ListEvents.
type ListFunc func(context.Context, *database.ListOptions[domain.EventField]) (*database.ListResult[*domain.Event], error)

// ListEach serves one keyset page of the events whose field is any of values:
// it reads the page of each value on its own and merges them in the page's
// order. It is how a list over several categories, event types, status
// classes or operations stays on an index.
//
// The events of one value are a range of an index that ends in
// (created_at, id), already in order, so each read stops at the page size. A
// single statement over several values has no such range: the database either
// walks every event of the project until it has a page, or collects every
// match and sorts it.
//
// opts carries the rest of the filter, the order, the limit and the cursor,
// and must not filter by field itself. The cursor is the list's own, the last
// row's (created_at, id), so a token from one call resumes every value behind
// that row, whichever value the row carried.
func ListEach(
	ctx context.Context,
	list ListFunc,
	opts *database.ListOptions[domain.EventField],
	field domain.EventField,
	values []string,
) (*database.ListResult[*domain.Event], error) {
	page := opts.Pagination
	// The values are read at once: each is a round trip to the project's
	// region, which from another region is most of the request.
	distinct := unique(values)
	results := make([]*database.ListResult[*domain.Event], len(distinct))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrentRanges)
	for i, value := range distinct {
		g.Go(func() error {
			sub := *opts
			sub.Filter = database.And(opts.Filter, database.Equal(database.Col(field), value))
			res, err := list(gctx, &sub)
			results[i] = res
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return merge(page, results), nil
}

// EachFunc reads, in one statement, the page of each of values: one result
// per value, in the order of values. A dialect offers it when it can run the
// ranges ListEach reads as the arms of one statement, each still a range of
// its index that stops at the page size.
type EachFunc func(ctx context.Context, opts *database.ListOptions[domain.EventField], field domain.EventField, values []string) ([]*database.ListResult[*domain.Event], error)

// EachLister is the statements of a dialect that offers an [EachFunc].
type EachLister interface {
	ListEventsEach(ctx context.Context, opts *database.ListOptions[domain.EventField], field domain.EventField, values []string) ([]*database.ListResult[*domain.Event], error)
}

// ListEachAtOnce is [ListEach] with the pages of every value read by one
// statement. On CockroachDB the parallel reads each took a connection of the
// small pool of a function instance, often a new one (50 to 120 ms each), and
// a list over nine categories waited for them in turns: about 300 ms even in
// the project's home region.
func ListEachAtOnce(
	ctx context.Context,
	each EachFunc,
	opts *database.ListOptions[domain.EventField],
	field domain.EventField,
	values []string,
) (*database.ListResult[*domain.Event], error) {
	results, err := each(ctx, opts, field, unique(values))
	if err != nil {
		return nil, err
	}
	return merge(opts.Pagination, results), nil
}

// merge serves the page of the per-value results: their rows in the page's
// order, cut at its limit, with a token when any value or the cut holds more.
func merge(page database.Page[domain.EventField], results []*database.ListResult[*domain.Event]) *database.ListResult[*domain.Event] {
	var merged []*domain.Event
	// A value that filled its own page may hold more behind it.
	more := false
	for _, res := range results {
		merged = append(merged, res.Items...)
		more = more || len(res.NextCursor) > 0
	}

	slices.SortFunc(merged, PageOrder(page))

	// The first rows of the merge are the page: no value holds a row that
	// belongs before the last of its own first page.
	if page.Limit != 0 && uint64(len(merged)) > uint64(page.Limit) {
		merged = merged[:page.Limit]
		more = true
	}
	result := &database.ListResult[*domain.Event]{Items: merged}
	if more && len(merged) > 0 && len(page.OrderBy.Columns) > 0 {
		last := merged[len(merged)-1]
		result.NextCursor = pagination.New(page.OrderBy, Schema.ValuesFrom(last, page.OrderBy.Columns)).Marshal()
	}
	return result
}

// PageOrder compares two events in the order of page: by (created_at, id),
// the end of every index a value's range is read from.
func PageOrder(page database.Page[domain.EventField]) func(a, b *domain.Event) int {
	return func(a, b *domain.Event) int {
		order := cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
		if page.OrderBy.Direction == database.OrderDesc {
			return -order
		}
		return order
	}
}

// maxConcurrentRanges bounds the ranges of one list read at once, so that
// one request holds few of the pool's connections.
const maxConcurrentRanges = 8

// unique drops a value named twice, which would list its events twice.
func unique(values []string) []string {
	distinct := make([]string, 0, len(values))
	for _, value := range values {
		if !slices.Contains(distinct, value) {
			distinct = append(distinct, value)
		}
	}
	return distinct
}
