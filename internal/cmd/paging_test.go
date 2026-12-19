package cmd

import (
	"context"
	"errors"
	"testing"
)

func TestPageSeq(t *testing.T) {
	fetch := func(_ context.Context, page, per int) ([]int, bool, error) {
		if per != 100 {
			t.Errorf("default page size = %d", per)
		}
		return []int{page * 10, page*10 + 1}, page == 3, nil
	}
	var got []int
	for v, err := range pageSeq(context.Background(), 0, fetch) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, v)
	}
	if len(got) != 6 || got[5] != 31 {
		t.Errorf("got %v", got)
	}

	// An empty page ends iteration even if the endpoint never says "last".
	n := 0
	for range pageSeq(context.Background(), 5, func(context.Context, int, int) ([]int, bool, error) { n++; return nil, false, nil }) {
	}
	if n != 1 {
		t.Errorf("fetched %d pages of an empty list", n)
	}

	boom := errors.New("boom")
	for _, err := range pageSeq(context.Background(), 5, func(context.Context, int, int) ([]int, bool, error) { return nil, false, boom }) {
		if !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	}
}
