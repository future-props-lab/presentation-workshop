package storage

import (
	"context"
	"database/sql"
	"math"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/sqlite"
)

// A plan contains only provider-owned changes. The common transaction publishes
// the document, reference outcome and receipt together or rolls them all back.
type projectChange[T any] struct {
	request  string
	expected int64
	assets   []string
	deleted  bool
	apply    func(*sql.Tx) (T, error)
}

func writeProject[T any](ctx context.Context, s *Store, scope operations.Scope,
	refresh func(context.Context) error,
	lookup func(context.Context, operations.Query, operations.Scope) (T, bool, error),
	plan func() (projectChange[T], error)) (T, error) {
	var zero T
	if s.References == nil {
		return zero, fault.New(503, "retention_unavailable", "素材引用协调器尚未连接")
	}
	unlock, err := s.projectWrites.Lock(ctx, scope.Owner, scope.Resource)
	if err != nil {
		return zero, err
	}
	defer unlock()
	read := operations.AuthorizedReplay(ctx, scope, refresh, lookup)
	if saved, found, err := read(s.db); err != nil || found {
		return saved, err
	}
	if err := refresh(ctx); err != nil {
		return zero, err
	}
	change, err := plan()
	if err != nil {
		return zero, err
	}
	if change.expected == math.MaxInt64 {
		return zero, fault.New(409, "revision_exhausted", "文稿修订版本已达上限")
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return zero, err
	}
	p, err := s.References.PrepareAttempt(ctx, scope.Owner, assets.ReferenceChange{
		RequestID: change.request, Kind: "project", ResourceID: scope.Resource, Expected: change.expected, Assets: change.assets,
	})
	if err != nil {
		s.References.AbortOnError(err, p)
		return zero, err
	}
	var result T
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if err := refresh(ctx); err != nil {
			return err
		}
		saved, err := change.apply(tx)
		if err != nil {
			return err
		}
		if err := s.References.Record(ctx, tx, p, change.expected+1, change.deleted); err != nil {
			return err
		}
		if err := operations.Record(ctx, tx, scope, saved); err != nil {
			return err
		}
		result = saved
		return refresh(ctx)
	})
	if err != nil {
		s.References.AbortOnError(err, p)
		return zero, err
	}
	if err := s.deliver(ctx, p); err != nil {
		return zero, err
	}
	return result, nil
}
