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

var storeTime = time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

func newOrganization(t *testing.T, id, name string, createdAt time.Time) *domain.Organization {
	t.Helper()

	org, err := domain.NewOrganization(id, name, name+"@example.com", createdAt)
	if err != nil {
		t.Fatalf("build organization %q: %v", id, err)
	}
	return org
}

// The mechanics below live in the shared store, so they are exercised once
// through a representative repository rather than repeated for all seven.

func TestStoreCreateAndFind(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewOrganizationRepository()

	if err := repository.Create(ctx, newOrganization(t, "org-1", "acme-corp", storeTime)); err != nil {
		t.Fatalf("create: %v", err)
	}

	found, err := repository.FindByID(ctx, "org-1")
	if err != nil || found.Name != "acme-corp" {
		t.Fatalf("find = %v, %v; want the stored organization", found, err)
	}

	if _, err := repository.FindByID(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("find missing: error = %v, want ErrNotFound", err)
	}
	if err := repository.Create(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("create nil: error = %v, want ErrInvalidInput", err)
	}
	if err := repository.Create(ctx, newOrganization(t, "org-1", "other-name", storeTime)); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate id: error = %v, want ErrAlreadyExists", err)
	}
}

func TestStoreEnforcesTheUniqueKey(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewOrganizationRepository()

	if err := repository.Create(ctx, newOrganization(t, "org-1", "acme-corp", storeTime)); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Names are compared case-insensitively.
	clash := newOrganization(t, "org-2", "acme-corp", storeTime)
	clash.Name = "ACME-CORP"
	if err := repository.Create(ctx, clash); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate name: error = %v, want ErrAlreadyExists", err)
	}

	// Deleting releases the name for reuse.
	if err := repository.Delete(ctx, "org-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := repository.Create(ctx, newOrganization(t, "org-3", "acme-corp", storeTime)); err != nil {
		t.Errorf("recreate with a released name: %v", err)
	}
}

func TestStoreListIsOrderedByCreation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewOrganizationRepository()

	// Inserted out of order on purpose.
	for _, seed := range []struct {
		id     string
		offset time.Duration
	}{
		{"org-3", 2 * time.Hour},
		{"org-1", 0},
		{"org-2", time.Hour},
	} {
		org := newOrganization(t, seed.id, "org-"+seed.id, storeTime.Add(seed.offset))
		if err := repository.Create(ctx, org); err != nil {
			t.Fatalf("create %s: %v", seed.id, err)
		}
	}

	orgs, err := repository.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := []string{"org-1", "org-2", "org-3"}
	if len(orgs) != len(want) {
		t.Fatalf("len = %d, want %d", len(orgs), len(want))
	}
	for i, id := range want {
		if orgs[i].ID != id {
			t.Errorf("orgs[%d].ID = %q, want %q", i, orgs[i].ID, id)
		}
	}
}

func TestStoreExistsAndDelete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewOrganizationRepository()

	if err := repository.Create(ctx, newOrganization(t, "org-1", "acme-corp", storeTime)); err != nil {
		t.Fatalf("create: %v", err)
	}

	for _, tt := range []struct {
		id   string
		want bool
	}{{"org-1", true}, {"missing", false}} {
		got, err := repository.Exists(ctx, tt.id)
		if err != nil {
			t.Fatalf("exists %q: %v", tt.id, err)
		}
		if got != tt.want {
			t.Errorf("exists(%q) = %v, want %v", tt.id, got, tt.want)
		}
	}

	if err := repository.Delete(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("delete missing: error = %v, want ErrNotFound", err)
	}
	if err := repository.Delete(ctx, "org-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := repository.Delete(ctx, "org-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("delete twice: error = %v, want ErrNotFound", err)
	}
}

func TestStoreHonoursCancelledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repository := memory.NewOrganizationRepository()
	org := newOrganization(t, "org-1", "acme-corp", storeTime)

	if err := repository.Create(ctx, org); !errors.Is(err, context.Canceled) {
		t.Errorf("Create error = %v, want context.Canceled", err)
	}
	if _, err := repository.FindByID(ctx, "org-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("FindByID error = %v, want context.Canceled", err)
	}
	if _, err := repository.Exists(ctx, "org-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("Exists error = %v, want context.Canceled", err)
	}
	if _, err := repository.List(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("List error = %v, want context.Canceled", err)
	}
	if err := repository.Delete(ctx, "org-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("Delete error = %v, want context.Canceled", err)
	}
}

// TestStoreIsConcurrencySafe is meaningful under -race.
func TestStoreIsConcurrencySafe(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewOrganizationRepository()

	const workers = 32
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := range workers {
		go func(i int) {
			defer wg.Done()

			id := fmt.Sprintf("org-%d", i)
			// t.Fatalf must not be called from a non-test goroutine.
			org, err := domain.NewOrganization(id, fmt.Sprintf("org-name-%d", i),
				fmt.Sprintf("ops%d@example.com", i), storeTime)
			if err != nil {
				t.Errorf("build %s: %v", id, err)
				return
			}
			if err := repository.Create(ctx, org); err != nil {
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

	orgs, err := repository.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(orgs) != workers {
		t.Errorf("len = %d, want %d", len(orgs), workers)
	}
}
