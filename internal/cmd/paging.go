package cmd

import (
	"context"
	"iter"
)

// pageSeq iterates every item of a page/per_page endpoint that has no SDK
// iterator. fetch returns one page and whether it was the last one; an empty
// page also ends the iteration. perPage <= 0 uses 100.
func pageSeq[T any](ctx context.Context, perPage int, fetch func(ctx context.Context, page, perPage int) (items []T, last bool, err error)) iter.Seq2[T, error] {
	if perPage <= 0 {
		perPage = 100
	}
	return func(yield func(T, error) bool) {
		for page := 1; ; page++ {
			items, last, err := fetch(ctx, page, perPage)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, it := range items {
				if !yield(it, nil) {
					return
				}
			}
			if last || len(items) == 0 {
				return
			}
		}
	}
}
