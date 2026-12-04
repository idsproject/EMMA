# Records CanCan Ability#can? results from the Rails application for the
# test fixture users, as a golden file for go/internal/authz.
#
# Each check is [user email, action, subject, record id or null, can?].
#
# Usage (from the repository root, with fixtures loaded in the test DB):
#   RAILS_ENV=test bin/rails runner go/testdata/contract/ability_matrix.rb > go/testdata/golden/2/ability_matrix.json
require 'json'

actions = %i[
  index list list_all list_org list_own show show_current show_select view
  new create edit edit_current edit_select update modify delete delete_select
  destroy remove manage dashboard download retrieve register backup
  bulk_new bulk_edit bulk_delete start_edit save cancel check upload
  members submissions downloads
]
models = { user: User, org: Org, upload: Upload, manifest: Manifest, download: Download, enrollment: Enrollment }

users = User.order(:id).to_a
orgs  = Org.order(:id).to_a
out = {
  users: users.map { |u| { id: u.id, email: u.email, role: u.role, org_id: u.org_id, org_exists: u.org.present? } },
  orgs:  orgs.map(&:id),
  checks: []
}
[nil, *users].each do |user|
  ability = Ability.new(user)
  acct = user&.email || 'anonymous'
  actions.each do |action|
    models.each_pair do |name, klass|
      out[:checks] << [acct, action, name, nil, ability.can?(action, klass)]
    end
    out[:checks] << [acct, action, :about, nil, ability.can?(action, :about)]
    users.each do |target|
      out[:checks] << [acct, action, :user, target.id, ability.can?(action, target)]
    end
    orgs.each do |target|
      out[:checks] << [acct, action, :org, target.id, ability.can?(action, target)]
    end
  end
end
puts '{'
puts '"users": ' + JSON.generate(out[:users]) + ','
puts '"orgs": ' + JSON.generate(out[:orgs]) + ','
puts '"checks": ['
puts out[:checks].map { JSON.generate(_1) }.join(",\n")
puts ']}'
