// Package paths holds the Go equivalents of the Rails named route helpers
// (`*_path`) from config/routes.rb.
//
// Each slice adds the helpers for the routes it translates. The foundation
// slice defines the helpers of its own routes plus the plain paths that the
// application layout links to (pages served by later slices).
package paths

import (
	"net/url"
	"strconv"
	"strings"
)

// Root is root_path ("/", HomeController#main).
func Root() string { return "/" }

// ---------------------------------------------------------------------------
// HealthController
// ---------------------------------------------------------------------------

// Version is version_path (GET /version).
func Version() string { return "/version" }

// VersionHealth is version_health_path (GET /health/version).
func VersionHealth() string { return "/health/version" }

// Healthcheck is healthcheck_path (GET /healthcheck).
func Healthcheck() string { return "/healthcheck" }

// CheckHealth is check_health_path (GET /health/check).
func CheckHealth() string { return "/health/check" }

// CheckSubsystemHealth is check_subsystem_health_path
// (GET /health/check/:subsystem); several subsystems may be comma-separated.
func CheckSubsystemHealth(subsystem ...string) string {
	return "/health/check/" + url.PathEscape(strings.Join(subsystem, ","))
}

// RunStateHealth is run_state_health_path (GET /health/run_state).
func RunStateHealth() string { return "/health/run_state" }

// SetRunStateHealth is set_run_state_health_path (PUT /health/run_state).
func SetRunStateHealth() string { return "/health/run_state" }

// SystemUnavailable is system_unavailable_path (GET /system_unavailable).
func SystemUnavailable() string { return "/system_unavailable" }

// ---------------------------------------------------------------------------
// MetricsController
// ---------------------------------------------------------------------------

// Metrics is the Prometheus exporter path (GET /metrics; not a Rails route).
func Metrics() string { return "/metrics" }

// MetricsTest is metrics_test_path (GET /metrics/test).
func MetricsTest() string { return "/metrics/test" }

// ---------------------------------------------------------------------------
// Link targets used by the layout (routes translated in later slices)
// ---------------------------------------------------------------------------

// Dashboard is dashboard_path (GET /home/dashboard; slice 8).
func Dashboard() string { return "/home/dashboard" }

// Welcome is welcome_path (GET /home/welcome; slice 8).
func Welcome() string { return "/home/welcome" }

// Org is org_index_path (GET /org; slice 3).
func Org() string { return "/org" }

// Help is help_path (GET /help/:id; slice 8).
func Help(topic string) string { return "/help/" + url.PathEscape(topic) }

// ControllerIndex is the index path of a controller (RouteHelper
// #get_path_for), e.g. "/search", "/upload", "/manifest".
func ControllerIndex(controller string) string { return "/" + controller }

// ---------------------------------------------------------------------------
// Authentication (devise_for :users and the devise_scope routes)
// ---------------------------------------------------------------------------

// Users is users_path (GET /users, AccountController#index).
func Users() string { return "/users" }

// NewUserSession is new_user_session_path (GET /users/sign_in).
func NewUserSession() string { return "/users/sign_in" }

// UserSession is user_session_path (POST /users/sign_in).
func UserSession() string { return "/users/sign_in" }

// DestroyUserSession is destroy_user_session_path (DELETE /users/sign_out).
func DestroyUserSession() string { return "/users/sign_out" }

// SignInLocal is sign_in_local_path (GET /users/sign_in_local).
func SignInLocal() string { return "/users/sign_in_local" }

// SignInAs is sign_in_as_path (GET /users/sign_in_as?id=); only routed
// with EMMA_TEST_SIGN_IN=true.
func SignInAs(id string) string { return "/users/sign_in_as?" + url.Values{"id": {id}}.Encode() }

// UserOIDCAuthorize is the OpenID Connect sign-in start (GET
// /users/auth/oidc), replacing user_shibboleth_omniauth_authorize_path.
func UserOIDCAuthorize() string { return "/users/auth/oidc" }

// UserOIDCCallback is the OpenID Connect redirect URI (GET
// /users/auth/oidc/callback), replacing user_shibboleth_omniauth_callback_path.
func UserOIDCCallback() string { return "/users/auth/oidc/callback" }

// NewUserPassword is new_user_password_path (GET /users/password/new).
func NewUserPassword() string { return "/users/password/new" }

// EditUserPassword is edit_user_password_path (GET /users/password/edit).
func EditUserPassword(token string) string {
	if token == "" {
		return "/users/password/edit"
	}
	return "/users/password/edit?" + url.Values{"reset_password_token": {token}}.Encode()
}

// UserPassword is user_password_path (POST/PUT/PATCH /users/password).
func UserPassword() string { return "/users/password" }

// CancelUserRegistration is cancel_user_registration_path (GET /users/cancel).
func CancelUserRegistration() string { return "/users/cancel" }

// NewUserRegistration is new_user_registration_path (GET /users/sign_up).
func NewUserRegistration() string { return "/users/sign_up" }

// EditUserRegistration is edit_user_registration_path (GET /users/edit).
func EditUserRegistration() string { return "/users/edit" }

// UserRegistration is user_registration_path (POST/PUT/PATCH/DELETE /users).
func UserRegistration() string { return "/users" }

// NewUser is new_user_path (GET /users/new).
func NewUser() string { return "/users/new" }

// CreateUser is create_user_path (PUT/PATCH/POST /users/create).
func CreateUser() string { return "/users/create" }

// EditSelectUser is edit_select_user_path (GET /users/edit_select).
func EditSelectUser() string { return "/users/edit_select" }

// EditUser is edit_user_path (GET /users/edit/:id).
func EditUser(id int64) string { return "/users/edit/" + strconv.FormatInt(id, 10) }

// UpdateUser is update_user_path (PUT/PATCH/POST /users/update/:id).
func UpdateUser(id int64) string { return "/users/update/" + strconv.FormatInt(id, 10) }

// ---------------------------------------------------------------------------
// AccountController
// ---------------------------------------------------------------------------

// AccountIndex is account_index_path (GET /account).
func AccountIndex() string { return "/account" }

// ListAllAccount is list_all_account_path (GET /account/list_all).
func ListAllAccount() string { return "/account/list_all" }

// ListOrgAccount is list_org_account_path (GET /account/list_org).
func ListOrgAccount() string { return "/account/list_org" }

// ShowCurrentAccount is show_current_account_path (GET /account/show_current).
func ShowCurrentAccount() string { return "/account/show_current" }

// ShowSelectAccount is show_select_account_path (GET /account/show_select).
func ShowSelectAccount() string { return "/account/show_select" }

// ShowAccount is show_account_path (GET /account/show/(:id)).
func ShowAccount(id string) string { return withID("/account/show", id) }

// NewAccount is new_account_path (GET /account/new).
func NewAccount() string { return "/account/new" }

// CreateAccount is create_account_path (PUT/PATCH/POST /account/create).
func CreateAccount() string { return "/account/create" }

// EditCurrentAccount is edit_current_account_path (GET /account/edit_current).
func EditCurrentAccount() string { return "/account/edit_current" }

// EditSelectAccount is edit_select_account_path (GET /account/edit_select).
func EditSelectAccount() string { return "/account/edit_select" }

// EditAccount is edit_account_path (GET /account/edit/(:id)).
func EditAccount(id string) string { return withID("/account/edit", id) }

// UpdateAccount is update_account_path (PUT/PATCH /account/update/:id).
func UpdateAccount(id string) string { return withID("/account/update", id) }

// DeleteSelectAccount is delete_select_account_path (GET /account/delete_select).
func DeleteSelectAccount() string { return "/account/delete_select" }

// DeleteAccount is delete_account_path (GET /account/delete/(:id)).
func DeleteAccount(id string) string { return withID("/account/delete", id) }

// DestroyAccount is destroy_account_path (DELETE /account/destroy/:id).
func DestroyAccount(id string) string { return withID("/account/destroy", id) }

func withID(base, id string) string {
	if id == "" {
		return base
	}
	return base + "/" + url.PathEscape(id)
}

// ---------------------------------------------------------------------------
// Organizations (OrgController)
// ---------------------------------------------------------------------------

// OrgIndex is org_index_path (GET /org).
func OrgIndex() string { return "/org" }

// ListAllOrg is list_all_org_path (GET /org/list_all).
func ListAllOrg() string { return "/org/list_all" }

// ShowCurrentOrg is show_current_org_path (GET /org/show_current).
func ShowCurrentOrg() string { return "/org/show_current" }

// ShowSelectOrg is show_select_org_path (GET /org/show_select).
func ShowSelectOrg() string { return "/org/show_select" }

// ShowOrg is show_org_path (GET /org/show/(:id)).
func ShowOrg(id string) string { return withID("/org/show", id) }

// NewOrg is new_org_path (GET /org/new).
func NewOrg() string { return "/org/new" }

// CreateOrg is create_org_path (POST|PUT|PATCH /org/create).
func CreateOrg() string { return "/org/create" }

// EditCurrentOrg is edit_current_org_path (GET /org/edit_current).
func EditCurrentOrg() string { return "/org/edit_current" }

// EditSelectOrg is edit_select_org_path (GET /org/edit_select).
func EditSelectOrg() string { return "/org/edit_select" }

// EditOrg is edit_org_path (GET /org/edit/(:id)).
func EditOrg(id string) string { return withID("/org/edit", id) }

// UpdateOrg is update_org_path (POST|PUT|PATCH /org/update/:id).
func UpdateOrg(id string) string { return withID("/org/update", id) }

// DeleteSelectOrg is delete_select_org_path (GET /org/delete_select).
func DeleteSelectOrg() string { return "/org/delete_select" }

// DeleteOrg is delete_org_path (GET /org/delete/(:id)).
func DeleteOrg(id string) string { return withID("/org/delete", id) }

// DestroyOrg is destroy_org_path (DELETE /org/destroy/:id).
func DestroyOrg(id string) string { return withID("/org/destroy", id) }

// ---------------------------------------------------------------------------
// EMMA membership enrollment (EnrollmentController)
// ---------------------------------------------------------------------------

// EnrollmentIndex is enrollment_index_path (GET /enrollment).
func EnrollmentIndex() string { return "/enrollment" }

// ShowSelectEnrollment is show_select_enrollment_path.
func ShowSelectEnrollment() string { return "/enrollment/show_select" }

// ShowEnrollment is show_enrollment_path (GET /enrollment/show/(:id)).
func ShowEnrollment(id string) string { return withID("/enrollment/show", id) }

// NewEnrollment is new_enrollment_path (GET /enrollment/new).
func NewEnrollment() string { return "/enrollment/new" }

// CreateEnrollment is create_enrollment_path (POST|PUT|PATCH /enrollment/create).
func CreateEnrollment() string { return "/enrollment/create" }

// EditSelectEnrollment is edit_select_enrollment_path.
func EditSelectEnrollment() string { return "/enrollment/edit_select" }

// EditEnrollment is edit_enrollment_path (GET /enrollment/edit/(:id)).
func EditEnrollment(id string) string { return withID("/enrollment/edit", id) }

// UpdateEnrollment is update_enrollment_path (POST|PUT|PATCH /enrollment/update/:id).
func UpdateEnrollment(id string) string { return withID("/enrollment/update", id) }

// DeleteSelectEnrollment is delete_select_enrollment_path.
func DeleteSelectEnrollment() string { return "/enrollment/delete_select" }

// DeleteEnrollment is delete_enrollment_path (GET /enrollment/delete/(:id)).
func DeleteEnrollment(id string) string { return withID("/enrollment/delete", id) }

// DestroyEnrollment is destroy_enrollment_path (DELETE /enrollment/destroy/:id).
func DestroyEnrollment(id string) string { return withID("/enrollment/destroy", id) }

// FinalizeEnrollment is finalize_enrollment_path (POST /enrollment/finalize)
// with its query parameters (id and the AccountMailer URL parameters).
func FinalizeEnrollment(query url.Values) string {
	if enc := query.Encode(); enc != "" {
		return "/enrollment/finalize?" + enc
	}
	return "/enrollment/finalize"
}

// Enroll is the GET /enroll redirect to new_enrollment_path.
func Enroll() string { return "/enroll" }

// ===========================================================================
// SearchController and SearchCallController (config/routes.rb)
// ===========================================================================

// SearchIndex is search_index_path.
func SearchIndex() string { return "/search" }

// Search is search_path(id).
func Search(id string) string { return "/search/" + url.PathEscape(id) }

// AdvancedSearch is advanced_search_path.
func AdvancedSearch() string { return "/search/advanced" }

// SearchDirect is search_direct_path.
func SearchDirect() string { return "/search/direct" }

// SearchAPI is search_api_path.
func SearchAPI() string { return "/search/api" }

// SearchValidate is search_validate_path.
func SearchValidate() string { return "/search/validate" }

// SearchCallIndex is search_call_index_path.
func SearchCallIndex() string { return "/search_call" }

// SearchCall is search_call_path(id).
func SearchCall(id string) string { return "/search_call/" + url.PathEscape(id) }

// ---------------------------------------------------------------------------
// UploadController (slice 5)
// ---------------------------------------------------------------------------

// UploadIndex is upload_index_path (GET /upload).
func UploadIndex() string { return "/upload" }

// ListAllUpload is list_all_upload_path (GET /upload/list_all).
func ListAllUpload() string { return "/upload/list_all" }

// ListOrgUpload is list_org_upload_path (GET /upload/list_org).
func ListOrgUpload() string { return "/upload/list_org" }

// ListOwnUpload is list_own_upload_path (GET /upload/list_own).
func ListOwnUpload() string { return "/upload/list_own" }

// ShowSelectUpload is show_select_upload_path (GET /upload/show_select).
func ShowSelectUpload() string { return "/upload/show_select" }

// ShowUpload is show_upload_path (GET /upload/show/(:id)).
func ShowUpload(id string) string { return withID("/upload/show", id) }

// NewUpload is new_upload_path (GET /upload/new).
func NewUpload() string { return "/upload/new" }

// CreateUpload is create_upload_path (POST|PUT|PATCH /upload/create).
func CreateUpload() string { return "/upload/create" }

// EditSelectUpload is edit_select_upload_path (GET /upload/edit_select).
func EditSelectUpload() string { return "/upload/edit_select" }

// EditUpload is edit_upload_path (GET /upload/edit/(:id)).
func EditUpload(id string) string { return withID("/upload/edit", id) }

// UpdateUpload is update_upload_path (PUT|PATCH /upload/update/:id).
func UpdateUpload(id string) string { return withID("/upload/update", id) }

// DeleteSelectUpload is delete_select_upload_path (GET /upload/delete_select).
func DeleteSelectUpload() string { return "/upload/delete_select" }

// DeleteUpload is delete_upload_path (GET /upload/delete/(:id)).
func DeleteUpload(id string) string { return withID("/upload/delete", id) }

// DestroyUpload is destroy_upload_path (DELETE /upload/destroy/:id).
func DestroyUpload(id string) string { return withID("/upload/destroy", id) }

// BulkReindexUpload is bulk_reindex_upload_path (GET /upload/bulk_reindex).
func BulkReindexUpload() string { return "/upload/bulk_reindex" }

// RenewUpload is renew_upload_path (POST /upload/renew).
func RenewUpload() string { return "/upload/renew" }

// ReeditUpload is reedit_upload_path (POST /upload/reedit).
func ReeditUpload() string { return "/upload/reedit" }

// CancelUpload is cancel_upload_path (GET|POST|PUT|PATCH /upload/cancel).
func CancelUpload() string { return "/upload/cancel" }

// CheckUpload is check_upload_path (GET /upload/check/:id).
func CheckUpload(id string) string { return withID("/upload/check", id) }

// UploadUpload is upload_upload_path (POST /upload/upload, the Uppy
// XHRUpload endpoint).
func UploadUpload() string { return "/upload/upload" }

// AdminUpload is admin_upload_path (GET /upload/admin).
func AdminUpload() string { return "/upload/admin" }

// UploadRecords is the unnamed GET /upload/records route (APTrust listing).
func UploadRecords() string { return "/upload/records" }

// FileDownload is file_download_path (GET /download/:id).
func FileDownload(id string) string { return withID("/download", id) }

// ===========================================================================
// ManifestController and ManifestItemController (slice 6)
// ===========================================================================

// ManifestIndex is manifest_index_path (GET /manifest).
func ManifestIndex() string { return "/manifest" }

// ListAllManifest is list_all_manifest_path (GET /manifest/list_all).
func ListAllManifest() string { return "/manifest/list_all" }

// ListOrgManifest is list_org_manifest_path (GET /manifest/list_org).
func ListOrgManifest() string { return "/manifest/list_org" }

// ListOwnManifest is list_own_manifest_path (GET /manifest/list_own).
func ListOwnManifest() string { return "/manifest/list_own" }

// ShowSelectManifest is show_select_manifest_path (GET /manifest/show_select).
func ShowSelectManifest() string { return "/manifest/show_select" }

// EditSelectManifest is edit_select_manifest_path (GET /manifest/edit_select).
func EditSelectManifest() string { return "/manifest/edit_select" }

// DeleteSelectManifest is delete_select_manifest_path
// (GET /manifest/delete_select).
func DeleteSelectManifest() string { return "/manifest/delete_select" }

// RemitSelectManifest is remit_select_manifest_path
// (GET /manifest/remit_select).
func RemitSelectManifest() string { return "/manifest/remit_select" }

// ShowManifest is show_manifest_path (GET /manifest/show/:id).
func ShowManifest(id string) string { return "/manifest/show/" + id }

// EditManifest is edit_manifest_path (GET /manifest/edit/:id).
func EditManifest(id string) string { return "/manifest/edit/" + id }

// DeleteManifest is delete_manifest_path (GET /manifest/delete/:id).
func DeleteManifest(id string) string { return "/manifest/delete/" + id }

// DestroyManifest is destroy_manifest_path (DELETE /manifest/destroy/:id).
func DestroyManifest(id string) string { return "/manifest/destroy/" + id }

// RemitManifest is remit_manifest_path (GET /manifest/remit/:id).
func RemitManifest(id string) string { return "/manifest/remit/" + id }

// NewManifest is new_manifest_path (GET /manifest/new).
func NewManifest() string { return "/manifest/new" }

// CreateManifest is create_manifest_path (PUT|PATCH|POST /manifest/create).
func CreateManifest() string { return "/manifest/create" }

// UpdateManifest is update_manifest_path (PUT|PATCH /manifest/update/:id).
func UpdateManifest(id string) string { return "/manifest/update/" + id }

// SaveManifest is save_manifest_path (PUT|PATCH|POST /manifest/save/:id).
func SaveManifest(id string) string { return "/manifest/save/" + id }

// CancelManifest is cancel_manifest_path
// (PUT|PATCH|POST /manifest/cancel/:id).
func CancelManifest(id string) string { return "/manifest/cancel/" + id }

// ManifestItemIndex is manifest_item_index_path
// (GET /manifest_item/:manifest).
func ManifestItemIndex(manifest string) string { return "/manifest_item/" + manifest }

// ShowManifestItem is show_manifest_item_path
// (GET /manifest_item/:manifest/:id).
func ShowManifestItem(manifest, id string) string {
	return "/manifest_item/" + manifest + "/" + id
}

// NewManifestItem is new_manifest_item_path
// (GET /manifest_item/new/:manifest).
func NewManifestItem(manifest string) string { return "/manifest_item/new/" + manifest }

// CreateManifestItem is create_manifest_item_path
// (PUT|PATCH|POST /manifest_item/create/:manifest).
func CreateManifestItem(manifest string) string { return "/manifest_item/create/" + manifest }

// EditManifestItem is edit_manifest_item_path
// (GET /manifest_item/edit/:manifest/:id).
func EditManifestItem(manifest, id string) string {
	return "/manifest_item/edit/" + manifest + "/" + id
}

// UpdateManifestItem is update_manifest_item_path
// (PUT|PATCH /manifest_item/update/:manifest/:id).
func UpdateManifestItem(manifest, id string) string {
	return "/manifest_item/update/" + manifest + "/" + id
}

// DeleteManifestItem is delete_manifest_item_path
// (GET /manifest_item/delete/:manifest/:id).
func DeleteManifestItem(manifest, id string) string {
	return "/manifest_item/delete/" + manifest + "/" + id
}

// DestroyManifestItem is destroy_manifest_item_path
// (DELETE /manifest_item/destroy/:manifest/:id).
func DestroyManifestItem(manifest, id string) string {
	return "/manifest_item/destroy/" + manifest + "/" + id
}

// ManifestItemUpload is manifest_item_upload_path
// (POST /manifest_item/upload; invoked from file-upload.js).
func ManifestItemUpload() string { return "/manifest_item/upload" }

// BulkNewManifestItem is bulk_new_manifest_item_path
// (GET /manifest_item/bulk/new/:manifest).
func BulkNewManifestItem(manifest string) string { return "/manifest_item/bulk/new/" + manifest }

// BulkCreateManifestItem is bulk_create_manifest_item_path
// (PUT|PATCH|POST /manifest_item/bulk/create/:manifest).
func BulkCreateManifestItem(manifest string) string {
	return "/manifest_item/bulk/create/" + manifest
}

// BulkEditManifestItem is bulk_edit_manifest_item_path
// (GET /manifest_item/bulk/edit/:manifest).
func BulkEditManifestItem(manifest string) string { return "/manifest_item/bulk/edit/" + manifest }

// BulkUpdateManifestItem is bulk_update_manifest_item_path
// (PUT|PATCH /manifest_item/bulk/update/:manifest).
func BulkUpdateManifestItem(manifest string) string {
	return "/manifest_item/bulk/update/" + manifest
}

// BulkFieldsManifestItem is bulk_fields_manifest_item_path
// (PUT|PATCH /manifest_item/bulk/fields/:manifest).
func BulkFieldsManifestItem(manifest string) string {
	return "/manifest_item/bulk/fields/" + manifest
}

// BulkDeleteManifestItem is bulk_delete_manifest_item_path
// (GET /manifest_item/bulk/delete/:manifest).
func BulkDeleteManifestItem(manifest string) string {
	return "/manifest_item/bulk/delete/" + manifest
}

// BulkDestroyManifestItem is bulk_destroy_manifest_item_path
// (DELETE /manifest_item/bulk/destroy/:manifest).
func BulkDestroyManifestItem(manifest string) string {
	return "/manifest_item/bulk/destroy/" + manifest
}
