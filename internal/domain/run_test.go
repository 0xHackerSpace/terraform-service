package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

var runCreatedAt = time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

func validRunParams() domain.RunParams {
	return domain.RunParams{
		ID:          "run-1",
		WorkspaceID: "ws-1",
		Message:     "queued from CI",
		CreatedBy:   "usr-1",
		CreatedAt:   runCreatedAt,
	}
}

func newRun(t *testing.T) *domain.Run {
	t.Helper()

	run, err := domain.NewRun(validRunParams())
	if err != nil {
		t.Fatalf("build run: %v", err)
	}
	return run
}

func TestNewRun(t *testing.T) {
	t.Parallel()

	t.Run("a new run starts pending", func(t *testing.T) {
		t.Parallel()

		run := newRun(t)
		if run.Status != domain.RunStatusPending {
			t.Errorf("status = %q, want pending", run.Status)
		}
		if !run.UpdatedAt.Equal(run.CreatedAt) {
			t.Errorf("updatedAt = %v, want it to match createdAt %v", run.UpdatedAt, run.CreatedAt)
		}
		if run.IsFinished() {
			t.Error("IsFinished() = true, want false for a pending run")
		}
	})

	t.Run("required fields", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name      string
			mutate    func(p *domain.RunParams)
			wantField string
		}{
			{"missing id", func(p *domain.RunParams) { p.ID = "" }, "id"},
			{"missing workspace", func(p *domain.RunParams) { p.WorkspaceID = "" }, "workspace_id"},
			{"missing creator", func(p *domain.RunParams) { p.CreatedBy = "" }, "created_by"},
			{"zero creation time", func(p *domain.RunParams) { p.CreatedAt = time.Time{} }, "created_at"},
			{
				"message with control characters",
				func(p *domain.RunParams) { p.Message = "apply\x00now" },
				"message",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()

				params := validRunParams()
				tt.mutate(&params)

				_, err := domain.NewRun(params)
				assertValidationError(t, err, tt.wantField)
			})
		}
	})

	t.Run("the message is optional", func(t *testing.T) {
		t.Parallel()

		params := validRunParams()
		params.Message = ""

		if _, err := domain.NewRun(params); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestRunTransitions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    []domain.RunStatus
		wantErr bool
	}{
		{
			name: "a full apply",
			path: []domain.RunStatus{
				domain.RunStatusPlanning, domain.RunStatusPlanned,
				domain.RunStatusApplying, domain.RunStatusApplied,
			},
		},
		{
			name: "a plan with no changes finishes",
			path: []domain.RunStatus{domain.RunStatusPlanning, domain.RunStatusPlannedAndFinished},
		},
		{
			name: "a plan can be discarded",
			path: []domain.RunStatus{
				domain.RunStatusPlanning, domain.RunStatusPlanned, domain.RunStatusDiscarded,
			},
		},
		{
			name: "a run can fail while planning",
			path: []domain.RunStatus{domain.RunStatusPlanning, domain.RunStatusErrored},
		},
		{
			name: "a pending run can be canceled",
			path: []domain.RunStatus{domain.RunStatusCanceled},
		},
		{
			name:    "planning cannot be skipped",
			path:    []domain.RunStatus{domain.RunStatusApplying},
			wantErr: true,
		},
		{
			name:    "a pending run cannot be applied",
			path:    []domain.RunStatus{domain.RunStatusApplied},
			wantErr: true,
		},
		{
			name: "an applied run is terminal",
			path: []domain.RunStatus{
				domain.RunStatusPlanning, domain.RunStatusPlanned,
				domain.RunStatusApplying, domain.RunStatusApplied, domain.RunStatusPlanning,
			},
			wantErr: true,
		},
		{
			name: "a discarded run cannot be applied",
			path: []domain.RunStatus{
				domain.RunStatusPlanning, domain.RunStatusPlanned,
				domain.RunStatusDiscarded, domain.RunStatusApplying,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			run := newRun(t)

			var err error
			at := runCreatedAt
			for _, next := range tt.path {
				at = at.Add(time.Minute)
				if err = run.TransitionTo(next, at); err != nil {
					break
				}
			}

			if tt.wantErr {
				if err == nil {
					t.Fatalf("error = nil, want the transition to %v to be refused", tt.path)
				}
				if !errors.Is(err, domain.ErrConflict) {
					t.Fatalf("error = %v, want it to wrap ErrConflict", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			want := tt.path[len(tt.path)-1]
			if run.Status != want {
				t.Errorf("status = %q, want %q", run.Status, want)
			}
			if !run.UpdatedAt.After(run.CreatedAt) {
				t.Errorf("updatedAt = %v, want it after createdAt %v", run.UpdatedAt, run.CreatedAt)
			}
			if run.IsFinished() != want.IsTerminal() {
				t.Errorf("IsFinished() = %v, want %v", run.IsFinished(), want.IsTerminal())
			}
		})
	}
}

func TestRunTransitionRejectsBadInput(t *testing.T) {
	t.Parallel()

	t.Run("an unknown status", func(t *testing.T) {
		t.Parallel()

		run := newRun(t)
		err := run.TransitionTo(domain.RunStatus("teleporting"), runCreatedAt.Add(time.Minute))
		assertValidationError(t, err, "status")
	})

	t.Run("the same status twice", func(t *testing.T) {
		t.Parallel()

		run := newRun(t)
		err := run.TransitionTo(domain.RunStatusPending, runCreatedAt.Add(time.Minute))
		if !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("error = %v, want it to wrap ErrConflict", err)
		}
	})

	t.Run("a zero timestamp", func(t *testing.T) {
		t.Parallel()

		run := newRun(t)
		err := run.TransitionTo(domain.RunStatusPlanning, time.Time{})
		assertValidationError(t, err, "updated_at")
	})

	t.Run("a refused transition leaves the run untouched", func(t *testing.T) {
		t.Parallel()

		run := newRun(t)
		before := run.UpdatedAt

		if err := run.TransitionTo(domain.RunStatusApplied, runCreatedAt.Add(time.Hour)); err == nil {
			t.Fatal("error = nil, want the transition refused")
		}
		if run.Status != domain.RunStatusPending {
			t.Errorf("status = %q, want it unchanged at pending", run.Status)
		}
		if !run.UpdatedAt.Equal(before) {
			t.Errorf("updatedAt = %v, want it unchanged at %v", run.UpdatedAt, before)
		}
	})
}

func TestRunStatus(t *testing.T) {
	t.Parallel()

	terminal := []domain.RunStatus{
		domain.RunStatusPlannedAndFinished, domain.RunStatusApplied,
		domain.RunStatusDiscarded, domain.RunStatusErrored, domain.RunStatusCanceled,
	}
	active := []domain.RunStatus{
		domain.RunStatusPending, domain.RunStatusPlanning,
		domain.RunStatusPlanned, domain.RunStatusApplying,
	}

	for _, status := range append(append([]domain.RunStatus{}, terminal...), active...) {
		if !status.Valid() {
			t.Errorf("%q.Valid() = false, want true", status)
		}
		if status.String() != string(status) {
			t.Errorf("String() = %q, want %q", status.String(), string(status))
		}
	}
	for _, status := range terminal {
		if !status.IsTerminal() {
			t.Errorf("%q.IsTerminal() = false, want true", status)
		}
	}
	for _, status := range active {
		if status.IsTerminal() {
			t.Errorf("%q.IsTerminal() = true, want false", status)
		}
	}
	for _, status := range []domain.RunStatus{"", "APPLIED", "queued"} {
		if status.Valid() {
			t.Errorf("%q.Valid() = true, want false", status)
		}
	}
}

func TestRunCanTransitionTo(t *testing.T) {
	t.Parallel()

	run := newRun(t)
	if !run.CanTransitionTo(domain.RunStatusPlanning) {
		t.Error("a pending run should be able to start planning")
	}
	if run.CanTransitionTo(domain.RunStatusApplied) {
		t.Error("a pending run should not be able to jump to applied")
	}
	// CanTransitionTo must not mutate.
	if run.Status != domain.RunStatusPending {
		t.Errorf("status = %q, want it unchanged", run.Status)
	}
}
