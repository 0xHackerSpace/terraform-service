package memory_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/repository/memory"
)

func newUser(t *testing.T, id, name, email string, createdAt time.Time) *domain.User {
	t.Helper()
	user, err := domain.NewUser(id, name, email, createdAt)
	if err != nil {
		t.Fatalf("build user: %v", err)
	}
	return user
}

func TestUserRepositoryCreate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		seed    []*domain.User
		user    *domain.User
		wantErr error
	}{
		{
			name: "creates a new user",
			user: newUser(t, "id-1", "Ada", "ada@example.com", now),
		},
		{
			name:    "rejects a duplicate id",
			seed:    []*domain.User{newUser(t, "id-1", "Ada", "ada@example.com", now)},
			user:    newUser(t, "id-1", "Grace", "grace@example.com", now),
			wantErr: domain.ErrAlreadyExists,
		},
		{
			name:    "rejects a duplicate email",
			seed:    []*domain.User{newUser(t, "id-1", "Ada", "ada@example.com", now)},
			user:    newUser(t, "id-2", "Ada Again", "ada@example.com", now),
			wantErr: domain.ErrAlreadyExists,
		},
		{
			name:    "rejects a nil user",
			user:    nil,
			wantErr: domain.ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			repository := memory.NewUserRepository()
			for _, user := range tt.seed {
				if err := repository.Create(ctx, user); err != nil {
					t.Fatalf("seed: %v", err)
				}
			}

			err := repository.Create(ctx, tt.user)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want it to wrap %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			stored, err := repository.FindByID(ctx, tt.user.ID)
			if err != nil {
				t.Fatalf("find created user: %v", err)
			}
			if stored.Email != tt.user.Email {
				t.Errorf("email = %q, want %q", stored.Email, tt.user.Email)
			}
		})
	}
}

func TestUserRepositoryFindByIDNotFound(t *testing.T) {
	t.Parallel()

	_, err := memory.NewUserRepository().FindByID(context.Background(), "missing")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("error = %v, want it to wrap %v", err, domain.ErrNotFound)
	}
}

func TestUserRepositoryStoresCopies(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewUserRepository()
	user := newUser(t, "id-1", "Ada", "ada@example.com", time.Now())

	if err := repository.Create(ctx, user); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Mutating the caller's value must not affect the stored entity.
	user.Name = "mutated"

	stored, err := repository.FindByID(ctx, "id-1")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Name != "Ada" {
		t.Errorf("name = %q, want %q: repository must store a copy", stored.Name, "Ada")
	}
}

func TestUserRepositoryListIsOrderedByCreationTime(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewUserRepository()
	base := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	// Inserted out of order on purpose.
	for _, seed := range []struct {
		id     string
		offset time.Duration
	}{
		{"id-3", 2 * time.Hour},
		{"id-1", 0},
		{"id-2", time.Hour},
	} {
		user := newUser(t, seed.id, "User "+seed.id, seed.id+"@example.com", base.Add(seed.offset))
		if err := repository.Create(ctx, user); err != nil {
			t.Fatalf("create %s: %v", seed.id, err)
		}
	}

	users, err := repository.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := []string{"id-1", "id-2", "id-3"}
	if len(users) != len(want) {
		t.Fatalf("len(users) = %d, want %d", len(users), len(want))
	}
	for i, id := range want {
		if users[i].ID != id {
			t.Errorf("users[%d].ID = %q, want %q", i, users[i].ID, id)
		}
	}
}

func TestUserRepositoryDelete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewUserRepository()
	user := newUser(t, "id-1", "Ada", "ada@example.com", time.Now())
	if err := repository.Create(ctx, user); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := repository.Delete(ctx, "id-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repository.FindByID(ctx, "id-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("find after delete: error = %v, want %v", err, domain.ErrNotFound)
	}
	if err := repository.Delete(ctx, "id-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second delete: error = %v, want %v", err, domain.ErrNotFound)
	}

	// The email must be released so it can be reused.
	if err := repository.Create(ctx, newUser(t, "id-2", "Ada", "ada@example.com", time.Now())); err != nil {
		t.Fatalf("recreate with released email: %v", err)
	}
}

func TestUserRepositoryHonoursCancelledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repository := memory.NewUserRepository()
	user := newUser(t, "id-1", "Ada", "ada@example.com", time.Now())

	if err := repository.Create(ctx, user); !errors.Is(err, context.Canceled) {
		t.Errorf("Create error = %v, want context.Canceled", err)
	}
	if _, err := repository.FindByID(ctx, "id-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("FindByID error = %v, want context.Canceled", err)
	}
	if _, err := repository.List(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("List error = %v, want context.Canceled", err)
	}
	if err := repository.Delete(ctx, "id-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("Delete error = %v, want context.Canceled", err)
	}
}

// TestUserRepositoryIsConcurrencySafe is meaningful under -race.
func TestUserRepositoryIsConcurrencySafe(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewUserRepository()

	const workers = 32
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := range workers {
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("id-%d", i)
			// t.Fatalf must not be called from a non-test goroutine.
			user, err := domain.NewUser(id, "User", fmt.Sprintf("user%d@example.com", i), time.Now())
			if err != nil {
				t.Errorf("build user %s: %v", id, err)
				return
			}
			if err := repository.Create(ctx, user); err != nil {
				t.Errorf("create %s: %v", id, err)
				return
			}
			if _, err := repository.FindByID(ctx, id); err != nil {
				t.Errorf("find %s: %v", id, err)
			}
			if _, err := repository.List(ctx); err != nil {
				t.Errorf("list: %v", err)
			}
		}(i)
	}
	wg.Wait()

	users, err := repository.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(users) != workers {
		t.Errorf("len(users) = %d, want %d", len(users), workers)
	}
}
