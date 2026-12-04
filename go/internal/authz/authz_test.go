package authz_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/locales"
)

func loadStore(t *testing.T) *i18n.Store {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatalf("load locales: %v", err)
	}
	return store
}

type matrixUser struct {
	ID        int64  `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	OrgID     *int64 `json:"org_id"`
	OrgExists bool   `json:"org_exists"`
}

type matrix struct {
	Users  []matrixUser `json:"users"`
	Orgs   []int64      `json:"orgs"`
	Checks [][]any      `json:"checks"`
}

// TestAbilityMatrix compares Can with Ability#can? as recorded from the Rails
// application for every fixture user (testdata/golden/2/ability_matrix.json,
// produced by testdata/contract/ability_matrix.rb).
func TestAbilityMatrix(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/golden/2/ability_matrix.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var m matrix
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse golden: %v", err)
	}
	roles := authz.LoadRoles(loadStore(t))
	abilities := map[string]*authz.Ability{"anonymous": authz.New(roles, nil)}
	users := map[int64]matrixUser{}
	for _, u := range m.Users {
		users[u.ID] = u
		abilities[u.Email] = authz.New(roles, &authz.Principal{
			ID: u.ID, Role: u.Role, OrgID: u.OrgID, OrgExists: u.OrgExists,
		})
	}
	failures := 0
	for _, c := range m.Checks {
		acct, _ := c[0].(string)
		action, _ := c[1].(string)
		subject, _ := c[2].(string)
		want, _ := c[4].(bool)
		var subj authz.Subject
		switch id := c[3].(type) {
		case float64:
			switch subject {
			case authz.User:
				u := users[int64(id)]
				subj = authz.RecordSubject(authz.UserRecord{ID: u.ID, OrgID: u.OrgID})
			case authz.Org:
				subj = authz.RecordSubject(authz.OrgRecord{ID: int64(id)})
			}
		default:
			subj = authz.ModelSubject(subject)
		}
		if got := abilities[acct].Can(action, subj); got != want {
			failures++
			if failures <= 25 {
				t.Errorf("%s can?(%s, %s %v) = %v; Rails: %v", acct, action, subject, c[3], got, want)
			}
		}
	}
	if failures > 0 {
		t.Errorf("%d of %d checks differ", failures, len(m.Checks))
	}
}

func TestRoles(t *testing.T) {
	roles := authz.LoadRoles(loadStore(t))
	want := []string{"anonymous", "observer", "uploadOnly", "standard", "manager", "administrator", "developer"}
	if len(roles.Order) != len(want) {
		t.Fatalf("Order = %v; want %v", roles.Order, want)
	}
	for i := range want {
		if roles.Order[i] != want[i] {
			t.Fatalf("Order = %v; want %v", roles.Order, want)
		}
	}
	tests := []struct {
		role, value string
		want        bool
	}{
		{"administrator", "manager", true},
		{"administrator", "administrator", true},
		{"administrator", "developer", false},
		{"developer", "administrator", true},
		{"manager", "manager", true},
		{"manager", "administrator", false},
		{"standard", "manager", false},
		{"standard", "downloading", true},
		{"uploadOnly", "downloading", false},
		{"bogus", "observer", true}, // anonymous has the "searching" capability
		{"manager", "", false},
	}
	for _, tt := range tests {
		if got := roles.HasRole(tt.role, tt.value); got != tt.want {
			t.Errorf("HasRole(%q, %q) = %v; want %v", tt.role, tt.value, got, tt.want)
		}
	}
}

func TestUnauthorizedMessage(t *testing.T) {
	store := loadStore(t)
	tests := []struct{ action, model, want string }{
		{"index", "user", "You are not authorized to list EMMA user accounts."},
		{"show", "user", "You are not authorized to view EMMA user accounts."},
		{"new", "user", "You are not authorized to create EMMA user accounts."},
		{"edit", "user", "You are not authorized to modify EMMA user accounts."},
		{"delete", "user", "You are not authorized to remove EMMA user accounts."},
		{"list_all", "user", "You are not authorized to list_all EMMA user accounts."},
		{"delete_select", "user", "You are not authorized to delete_select EMMA user accounts."},
		{"edit_current", "user", "You are not authorized to edit_current EMMA user accounts."},
	}
	for _, tt := range tests {
		if got := authz.UnauthorizedMessage(store, tt.action, tt.model); got != tt.want {
			t.Errorf("UnauthorizedMessage(%s, %s) = %q; want %q", tt.action, tt.model, got, tt.want)
		}
	}
}
