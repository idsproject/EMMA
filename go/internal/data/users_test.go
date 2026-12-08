package data_test

import (
	"testing"

	"github.com/idsproject/emma/internal/data"
)

// TestUserValidation translates test/models/user_test.rb.
func TestUserValidation(t *testing.T) {
	tests := []struct {
		name  string
		email string
		valid bool
	}{
		{"model - valid user", "test_example@one_university.edu", true},
		{"model - user must have an email address", "", false},
		{"model - user must have a valid email address", "test_example", false},
	}
	for _, tt := range tests {
		err := data.ValidateCreate(&data.User{Email: tt.email})
		if (err == nil) != tt.valid {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}

func TestAssign(t *testing.T) {
	m := data.UserModel{Hasher: func(pw string) (string, error) { return "hash:" + pw, nil }}
	u := &data.User{}
	err := m.Assign(u, map[string]string{
		"email": " A@B.EDU ", "first_name": "", "status": "active", "org_id": "5",
		"encrypted_password": "injected", "sign_in_count": "99", "password": "pw",
	})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "a@b.edu" || u.FirstName != nil || u.StatusDate == nil || *u.OrgID != 5 {
		t.Errorf("assign: %+v", u)
	}
	if u.EncryptedPassword != "hash:pw" || u.SignInCount != 0 {
		t.Error("system columns must not be mass-assigned")
	}
}

func TestParseSort(t *testing.T) {
	keys, err := data.ParseSort("email_rev, created")
	if err != nil || len(keys) != 2 || keys[0] != (data.SortKey{Column: "email", Desc: true}) || keys[1].Column != "created_at" {
		t.Errorf("ParseSort: %v %v", keys, err)
	}
	if _, err := data.ParseSort("first-name"); err == nil {
		t.Error("raw SQL sort accepted")
	}
}
