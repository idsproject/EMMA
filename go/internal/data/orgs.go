package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
)

// Org is a row of the "orgs" table (app/models/org.rb).
type Org = dbgen.Org

// OrgNoneID is Org::INTERNAL_ID: the pseudo-organization of users that
// belong to no member organization (administrators).
const OrgNoneID int64 = 0

// OrgLabel is Org#label (the long name).
func OrgLabel(o *Org) string {
	if o == nil || o.LongName == nil {
		return ""
	}
	return *o.LongName
}

// OrgStatus returns the org's status ("" when unset).
func OrgStatus(o *Org) string {
	if o == nil || o.Status == nil {
		return ""
	}
	return *o.Status
}

// OrgModel gives read access to the "orgs" table. Organization maintenance
// is translated with the Orgs and enrollment slice.
type OrgModel struct {
	DB *pgxpool.Pool
}

// Get returns the organization with the given id.
func (m OrgModel) Get(ctx context.Context, id int64) (*Org, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	o, err := dbgen.New(m.DB).GetOrg(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get org %d: %w", id, notFound(err))
	}
	return &o, nil
}

// List returns every organization ordered by name.
func (m OrgModel) List(ctx context.Context) ([]Org, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	list, err := dbgen.New(m.DB).ListOrgs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list orgs: %w", err)
	}
	return list, nil
}
