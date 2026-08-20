package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// store is the concurrency-safe map every in-memory repository is built on.
// Without it each adapter would repeat the same mutex, the same context check
// and the same uniqueness bookkeeping; with seven of them that duplication is
// worth removing.
//
// It deliberately knows nothing about any particular entity: identity,
// uniqueness and copying are supplied by the repository that embeds it.
type store[T any] struct {
	mu    sync.RWMutex
	items map[string]T

	// name appears in error messages, e.g. `workspace id "ws-1"`.
	name string
	// id extracts the primary key.
	id func(T) string
	// uniqueKey extracts a secondary unique key, or "" when the entity has
	// none. Returning "" for a particular value disables the check for it.
	uniqueKey func(T) string
	// clone deep-copies an entity. A nil clone means a plain value copy is
	// enough — correct only for entities holding no reference types.
	clone func(T) T

	unique map[string]string // unique key -> id
}

func newStore[T any](name string, id func(T) string, uniqueKey func(T) string, clone func(T) T) *store[T] {
	return &store[T]{
		items:     make(map[string]T),
		name:      name,
		id:        id,
		uniqueKey: uniqueKey,
		clone:     clone,
		unique:    make(map[string]string),
	}
}

func (s *store[T]) copy(item T) T {
	if s.clone == nil {
		return item
	}
	return s.clone(item)
}

func (s *store[T]) keyOf(item T) string {
	if s.uniqueKey == nil {
		return ""
	}
	return s.uniqueKey(item)
}

// create stores a new entity, refusing a duplicate id or unique key.
func (s *store[T]) create(ctx context.Context, item T) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.id(item)
	if _, exists := s.items[id]; exists {
		return fmt.Errorf("%s id %q: %w", s.name, id, domain.ErrAlreadyExists)
	}
	if key := s.keyOf(item); key != "" {
		if _, exists := s.unique[key]; exists {
			return fmt.Errorf("%s %q: %w", s.name, key, domain.ErrAlreadyExists)
		}
		s.unique[key] = id
	}

	s.items[id] = s.copy(item)
	return nil
}

// update replaces an existing entity.
//
// The unique key must not change. Nothing renames an entity today — a run has
// no unique key, and a module's key is its immutable registry triple — so
// rather than carry re-indexing logic no caller can reach, a changed key is
// refused loudly. Whoever adds a rename will get this error, not a corrupt
// index.
func (s *store[T]) update(ctx context.Context, item T) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.id(item)
	existing, ok := s.items[id]
	if !ok {
		return fmt.Errorf("%s id %q: %w", s.name, id, domain.ErrNotFound)
	}
	if s.keyOf(item) != s.keyOf(existing) {
		return fmt.Errorf("%s id %q: this store does not support renaming: %w",
			s.name, id, domain.ErrConflict)
	}

	s.items[id] = s.copy(item)
	return nil
}

// findByID returns a copy of the stored entity, or ErrNotFound.
func (s *store[T]) findByID(ctx context.Context, id string) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	item, ok := s.items[id]
	if !ok {
		return zero, fmt.Errorf("%s id %q: %w", s.name, id, domain.ErrNotFound)
	}
	return s.copy(item), nil
}

// exists reports whether an entity is present, without copying it.
func (s *store[T]) exists(ctx context.Context, id string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.items[id]
	return ok, nil
}

// list returns the entities matching keep, ordered by less. A nil keep matches
// everything.
func (s *store[T]) list(ctx context.Context, keep func(T) bool, less func(a, b T) bool) ([]T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	items := make([]T, 0, len(s.items))
	for _, item := range s.items {
		if keep == nil || keep(item) {
			items = append(items, s.copy(item))
		}
	}
	s.mu.RUnlock()

	sort.Slice(items, func(i, j int) bool { return less(items[i], items[j]) })
	return items, nil
}

// count reports how many entities match keep. It exists so a parent can refuse
// to delete itself while children remain, without loading them.
func (s *store[T]) count(ctx context.Context, keep func(T) bool) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	total := 0
	for _, item := range s.items {
		if keep == nil || keep(item) {
			total++
		}
	}
	return total, nil
}

// delete removes an entity and releases its unique key, or returns ErrNotFound.
func (s *store[T]) delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[id]
	if !ok {
		return fmt.Errorf("%s id %q: %w", s.name, id, domain.ErrNotFound)
	}
	delete(s.items, id)
	if key := s.keyOf(item); key != "" {
		delete(s.unique, key)
	}
	return nil
}

// byCreation orders entities oldest first, falling back to the id so the order
// is stable for entities created within the same clock tick. Every repository
// lists in this order, so the rule is written once.
func byCreation[T any](createdAt func(T) time.Time, id func(T) string) func(a, b T) bool {
	return func(a, b T) bool {
		if createdAt(a).Equal(createdAt(b)) {
			return id(a) < id(b)
		}
		return createdAt(a).Before(createdAt(b))
	}
}
