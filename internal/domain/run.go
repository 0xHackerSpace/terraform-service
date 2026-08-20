package domain

import (
	"fmt"
	"time"
)

// RunStatus is the position of a run in its lifecycle.
type RunStatus string

const (
	// RunStatusPending is a run that has been queued but not started.
	RunStatusPending RunStatus = "pending"
	// RunStatusPlanning is a run whose plan is being computed.
	RunStatusPlanning RunStatus = "planning"
	// RunStatusPlanned is a plan with changes, awaiting apply or discard.
	RunStatusPlanned RunStatus = "planned"
	// RunStatusPlannedAndFinished is a plan with no changes; there is nothing
	// to apply, so the run is complete.
	RunStatusPlannedAndFinished RunStatus = "planned_and_finished"
	// RunStatusApplying is a plan being applied.
	RunStatusApplying RunStatus = "applying"
	// RunStatusApplied is a successfully applied run.
	RunStatusApplied RunStatus = "applied"
	// RunStatusDiscarded is a plan that was abandoned without applying.
	RunStatusDiscarded RunStatus = "discarded"
	// RunStatusErrored is a run that failed.
	RunStatusErrored RunStatus = "errored"
	// RunStatusCanceled is a run stopped by an operator.
	RunStatusCanceled RunStatus = "canceled"
)

// runTransitions is the lifecycle, written out once. A status absent from this
// map, or mapped to no successors, is terminal.
//
//	pending ──▶ planning ──▶ planned ──▶ applying ──▶ applied
//	                    └──▶ planned_and_finished
//
// Every non-terminal status may additionally fail (errored) or be stopped
// (canceled); a planned run may also be discarded.
var runTransitions = map[RunStatus][]RunStatus{
	RunStatusPending: {
		RunStatusPlanning, RunStatusCanceled, RunStatusErrored,
	},
	RunStatusPlanning: {
		RunStatusPlanned, RunStatusPlannedAndFinished, RunStatusCanceled, RunStatusErrored,
	},
	RunStatusPlanned: {
		RunStatusApplying, RunStatusDiscarded, RunStatusCanceled, RunStatusErrored,
	},
	RunStatusApplying: {
		RunStatusApplied, RunStatusCanceled, RunStatusErrored,
	},
	RunStatusPlannedAndFinished: nil,
	RunStatusApplied:            nil,
	RunStatusDiscarded:          nil,
	RunStatusErrored:            nil,
	RunStatusCanceled:           nil,
}

// Valid reports whether the status is one the platform understands.
func (s RunStatus) Valid() bool {
	_, ok := runTransitions[s]
	return ok
}

// IsTerminal reports whether the run can no longer change status.
func (s RunStatus) IsTerminal() bool {
	return len(runTransitions[s]) == 0
}

func (s RunStatus) String() string { return string(s) }

// Run is a single execution of Terraform against a workspace.
type Run struct {
	ID          string
	WorkspaceID string
	Status      RunStatus
	// Message is the operator-supplied reason for the run.
	Message string
	// IsDestroy plans the destruction of every managed resource.
	IsDestroy bool
	// AutoApply was resolved at creation time from the workspace, so changing
	// the workspace later does not retroactively alter a queued run.
	AutoApply bool
	// CreatedBy is the ID of the user who queued the run.
	CreatedBy string
	CreatedAt time.Time
	// UpdatedAt moves with every status transition.
	UpdatedAt time.Time
}

// RunParams carries the input of NewRun.
type RunParams struct {
	ID          string
	WorkspaceID string
	Message     string
	IsDestroy   bool
	AutoApply   bool
	CreatedBy   string
	CreatedAt   time.Time
}

// NewRun builds a valid Run or reports why the input is unacceptable.
//
// Invariants: ID, WorkspaceID and CreatedBy are well-formed; Message is
// optional; CreatedAt is set. A new run always starts pending — the status is
// not a parameter, because a run cannot be created part-way through its
// lifecycle.
func NewRun(params RunParams) (*Run, error) {
	id, err := validateID("id", params.ID)
	if err != nil {
		return nil, err
	}
	workspaceID, err := validateID("workspace_id", params.WorkspaceID)
	if err != nil {
		return nil, err
	}
	createdBy, err := validateID("created_by", params.CreatedBy)
	if err != nil {
		return nil, err
	}
	message, err := validateOptionalText("message", params.Message, maxDescriptionLength)
	if err != nil {
		return nil, err
	}
	if params.CreatedAt.IsZero() {
		return nil, newValidationError("created_at", "must not be zero")
	}

	createdAt := params.CreatedAt.UTC()
	return &Run{
		ID:          id,
		WorkspaceID: workspaceID,
		Status:      RunStatusPending,
		Message:     message,
		IsDestroy:   params.IsDestroy,
		AutoApply:   params.AutoApply,
		CreatedBy:   createdBy,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}, nil
}

// CanTransitionTo reports whether the run may move to the given status.
func (r *Run) CanTransitionTo(next RunStatus) bool {
	for _, allowed := range runTransitions[r.Status] {
		if allowed == next {
			return true
		}
	}
	return false
}

// TransitionTo advances the run's status and stamps UpdatedAt.
//
// An illegal move returns a *ValidationError on the status field, so it
// classifies as ErrInvalidInput. That is a deliberate simplification: no use
// case exposes transitions over HTTP yet, and when one does, answering 409
// rather than 400 is worth revisiting — see docs/sdd/005-domain-model.md.
func (r *Run) TransitionTo(next RunStatus, at time.Time) error {
	if !next.Valid() {
		return newValidationError("status", fmt.Sprintf("%q is not a known run status", next))
	}
	if at.IsZero() {
		return newValidationError("updated_at", "must not be zero")
	}
	if r.Status == next {
		return newValidationError("status", fmt.Sprintf("run is already %s", next))
	}
	if !r.CanTransitionTo(next) {
		return newValidationError("status", fmt.Sprintf("a %s run cannot become %s", r.Status, next))
	}

	r.Status = next
	r.UpdatedAt = at.UTC()
	return nil
}

// IsFinished reports whether the run has reached a terminal status.
func (r *Run) IsFinished() bool { return r.Status.IsTerminal() }
