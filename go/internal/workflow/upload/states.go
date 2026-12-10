// Package upload is the single-entry upload workflow
// (app/models/workflow.rb, app/models/upload_workflow.rb,
// app/models/upload_workflow/single.rb and single/{create,edit,remove}.rb):
// an explicit state machine replacing the workflow gem.
//
// States and events keep the names stored in uploads.state and
// uploads.edit_state. Each variant (create, edit, remove) has its own
// transition table, copied from the Rails `workflow do ... end` blocks with
// their guards. Entering a state runs the same actions as the Rails
// on_<state>_entry methods, which may fire further events.
package upload

// State is a workflow state name.
type State string

// Event is a workflow event name.
type Event string

// Variant is the workflow type (and the record's phase).
type Variant string

// Variants.
const (
	Create Variant = "create"
	Edit   Variant = "edit"
	Remove Variant = "remove"
)

// States (Workflow::Base::States::STATES).
const (
	Starting    State = "starting"
	Creating    State = "creating"
	Validating  State = "validating"
	Submitting  State = "submitting"
	Submitted   State = "submitted"
	Editing     State = "editing"
	Replacing   State = "replacing"
	Modifying   State = "modifying"
	Modified    State = "modified"
	Removing    State = "removing"
	Removed     State = "removed"
	Scheduling  State = "scheduling"
	Assigning   State = "assigning"
	Holding     State = "holding"
	Assigned    State = "assigned"
	Reviewing   State = "reviewing"
	Rejected    State = "rejected"
	Approved    State = "approved"
	Staging     State = "staging"
	Unretrieved State = "unretrieved"
	Retrieved   State = "retrieved"
	Indexing    State = "indexing"
	Indexed     State = "indexed"
	Suspended   State = "suspended"
	Failed      State = "failed"
	Canceled    State = "canceled"
	Completed   State = "completed"
	Resuming    State = "resuming"
	Purged      State = "purged"
)

// Events (Workflow::Base::Events::EVENTS).
const (
	EvStart    Event = "start"
	EvCreate   Event = "create"
	EvEdit     Event = "edit"
	EvRemove   Event = "remove"
	EvCancel   Event = "cancel"
	EvSubmit   Event = "submit"
	EvUpload   Event = "upload"
	EvAbort    Event = "abort"
	EvAdvance  Event = "advance"
	EvFail     Event = "fail"
	EvSuspend  Event = "suspend"
	EvSchedule Event = "schedule"
	EvApprove  Event = "approve"
	EvReject   Event = "reject"
	EvHold     Event = "hold"
	EvAssign   Event = "assign"
	EvReview   Event = "review"
	EvIndex    Event = "index"
	EvTimeout  Event = "timeout"
	EvResume   Event = "resume"
	EvPurge    Event = "purge"
	EvReset    Event = "reset"
)

// hiddenStates are Workflow::Base::States::HIDDEN_STATE (not recorded as
// the previous state).
var hiddenStates = map[State]bool{
	Starting: true, Suspended: true, Failed: true, Canceled: true, Completed: true, Resuming: true, Purged: true,
}

// Guard is an event condition (IF_* in Workflow::Base::Roles).
type Guard int

// Guards.
const (
	Always    Guard = iota
	Submitter       // IF_SUBMITTER
	Reviewer        // IF_REVIEWER
	Admin           // IF_ADMIN
	Dev             // IF_DEV
	SysDebug        // IF_SYS_DEBUG (DEBUG_WORKFLOW is off: never)
	DevDebug        // IF_DEV_DEBUG (DEBUG_WORKFLOW is off: never)
	Complete        // IF_COMPLETE (user role and complete?)
)

// Transition is one `event :e, transitions_to: :s, **guard` entry.
type Transition struct {
	Event Event
	To    State
	Guard Guard
}

// Table is a workflow definition: the transitions of each state in order.
type Table map[State][]Transition

// review, submission, finalization, terminal and pseudo states shared by the
// variants, parameterized by the state a resubmission returns to (edit).
func commonStates(t Table, back State, editTerminal bool) {
	t[Scheduling] = []Transition{{EvAssign, Assigned, Always}, {EvAdvance, Assigning, Always}}
	t[Assigning] = []Transition{{EvHold, Holding, Always}, {EvAssign, Assigned, Always}, {EvAdvance, Assigned, Always}}
	t[Holding] = []Transition{
		{EvEdit, back, Submitter}, {EvCancel, Canceled, Submitter}, {EvPurge, Purged, Admin},
		{EvTimeout, Holding, Always}, {EvFail, Failed, Always}, {EvAdvance, Assigning, Always},
	}
	t[Assigned] = []Transition{
		{EvEdit, back, Submitter}, {EvCancel, Canceled, Submitter}, {EvPurge, Purged, Always}, {EvReview, Reviewing, Reviewer},
	}
	t[Reviewing] = []Transition{{EvReject, Rejected, Reviewer}, {EvApprove, Approved, Reviewer}}
	t[Rejected] = []Transition{{EvPurge, Purged, Admin}, {EvEdit, back, Submitter}, {EvCancel, Canceled, Submitter}}
	t[Approved] = []Transition{{EvAdvance, Staging, Always}}
	t[Staging] = []Transition{{EvCancel, Canceled, Submitter}, {EvIndex, Indexing, Always}, {EvAdvance, Unretrieved, Always}}
	t[Unretrieved] = []Transition{
		{EvCancel, Canceled, Submitter}, {EvFail, Failed, Always}, {EvTimeout, Unretrieved, Always}, {EvAdvance, Retrieved, Always},
	}
	t[Retrieved] = []Transition{{EvAdvance, Indexing, Always}}
	t[Indexing] = []Transition{
		{EvCancel, Canceled, Submitter}, {EvFail, Failed, Always}, {EvTimeout, Indexing, Always}, {EvAdvance, Indexed, Always},
	}
	t[Indexed] = []Transition{{EvAdvance, Completed, Always}}
	terminal := func(extra ...Transition) []Transition {
		base := []Transition{{EvPurge, Purged, Admin}, {EvReset, Starting, DevDebug}, {EvResume, Resuming, Dev}}
		return append(base, extra...)
	}
	var edit []Transition
	if editTerminal {
		edit = []Transition{{EvEdit, Editing, Submitter}}
	}
	t[Suspended] = terminal(edit...)
	t[Failed] = terminal(edit...)
	t[Canceled] = terminal(edit...)
	t[Completed] = append([]Transition{{EvPurge, Purged, Admin}, {EvReset, Starting, DevDebug}}, edit...)
	t[Resuming] = nil
	t[Purged] = nil
}

// CreateTable is UploadWorkflow::Single::Create.
var CreateTable = func() Table {
	t := Table{
		Starting:   {{EvStart, Starting, SysDebug}, {EvCancel, Canceled, Submitter}, {EvCreate, Creating, Submitter}},
		Creating:   {{EvCancel, Canceled, Submitter}, {EvSubmit, Submitting, Complete}, {EvUpload, Validating, Submitter}},
		Validating: {{EvPurge, Purged, Admin}, {EvReject, Creating, Always}, {EvCancel, Canceled, Submitter}, {EvSubmit, Submitting, Submitter}},
		Submitting: {{EvPurge, Purged, Admin}, {EvReject, Creating, Always}, {EvCancel, Canceled, Always}, {EvAdvance, Submitted, Always}},
		Submitted:  {{EvPurge, Purged, Admin}, {EvSchedule, Scheduling, Always}, {EvAdvance, Staging, Always}},
	}
	commonStates(t, Creating, false)
	return t
}()

// EditTable is UploadWorkflow::Single::Edit.
var EditTable = func() Table {
	t := Table{
		Starting:  {{EvStart, Starting, SysDebug}, {EvCancel, Canceled, Submitter}, {EvEdit, Editing, Submitter}},
		Editing:   {{EvCancel, Canceled, Submitter}, {EvSubmit, Modifying, Complete}, {EvUpload, Replacing, Submitter}},
		Replacing: {{EvPurge, Purged, Admin}, {EvReject, Editing, Always}, {EvCancel, Canceled, Submitter}, {EvSubmit, Modifying, Submitter}},
		Modifying: {{EvPurge, Purged, Admin}, {EvReject, Editing, Always}, {EvCancel, Canceled, Always}, {EvAdvance, Modified, Always}},
		Modified:  {{EvPurge, Purged, Admin}, {EvSchedule, Scheduling, Always}, {EvAdvance, Staging, Always}},
	}
	commonStates(t, Editing, true)
	return t
}()

// RemoveTable is UploadWorkflow::Single::Remove.
var RemoveTable = func() Table {
	t := Table{
		Starting: {{EvStart, Starting, SysDebug}, {EvCancel, Canceled, Submitter}, {EvRemove, Removing, Submitter}},
		Removing: {{EvCancel, Canceled, Submitter}, {EvSubmit, Removed, Submitter}},
		Removed:  {{EvFail, Failed, Always}, {EvAdvance, Staging, Always}},
	}
	commonStates(t, Starting, false)
	// The removal workflow has no review sub-sequence and its unretrieved
	// state cannot be canceled.
	for _, s := range []State{Scheduling, Assigning, Holding, Assigned, Reviewing, Rejected, Approved} {
		delete(t, s)
	}
	t[Unretrieved] = []Transition{{EvFail, Failed, Always}, {EvTimeout, Unretrieved, Always}, {EvAdvance, Retrieved, Always}}
	return t
}()

// TableFor returns the table of a variant.
func TableFor(v Variant) Table {
	switch v {
	case Edit:
		return EditTable
	case Remove:
		return RemoveTable
	}
	return CreateTable
}

// Column is the record column holding the variant's state
// (UploadWorkflow::{Create,Edit,Remove}::STATE_COLUMN).
func (v Variant) Column() string {
	if v == Create {
		return "state"
	}
	return "edit_state"
}

// Role is a workflow role (Workflow::Base::Roles::WF_ROLE).
type Role string

// Workflow roles.
const (
	UserRole      Role = "user_wf"
	SubmitterRole Role = "submitter_wf"
	ReviewerRole  Role = "reviewer_wf"
	AdminRole     Role = "admin_wf"
	SystemRole    Role = "system_wf"
	DeveloperRole Role = "developer_wf"
)

// roleSets are WF_ROLE (each primary role with the roles it includes).
var roleSets = map[Role][]Role{
	UserRole:      {UserRole, SubmitterRole},
	SubmitterRole: {SubmitterRole},
	ReviewerRole:  {ReviewerRole},
	AdminRole:     {AdminRole, SubmitterRole, ReviewerRole},
	SystemRole:    {SystemRole, SubmitterRole, ReviewerRole, AdminRole},
	DeveloperRole: {DeveloperRole, UserRole, SubmitterRole, ReviewerRole, AdminRole, SystemRole},
}

// HasRole reports whether primary includes r.
func HasRole(primary, r Role) bool {
	for _, x := range roleSets[primary] {
		if x == r {
			return true
		}
	}
	return false
}
