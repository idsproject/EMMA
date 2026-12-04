// Package paths holds the Go equivalents of the Rails named route helpers
// (`*_path`) from config/routes.rb.
//
// Each slice adds the helpers for the routes it translates. The foundation
// slice defines the helpers of its own routes plus the plain paths that the
// application layout links to (pages served by later slices).
package paths

import (
	"net/url"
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

// NewUserSession is new_user_session_path (GET /users/sign_in; slice 2).
func NewUserSession() string { return "/users/sign_in" }

// DestroyUserSession is destroy_user_session_path (DELETE /users/sign_out;
// slice 2).
func DestroyUserSession() string { return "/users/sign_out" }

// Dashboard is dashboard_path (GET /home/dashboard; slice 8).
func Dashboard() string { return "/home/dashboard" }

// Help is help_path (GET /help/:id; slice 8).
func Help(topic string) string { return "/help/" + url.PathEscape(topic) }

// ControllerIndex is the index path of a controller (RouteHelper
// #get_path_for), e.g. "/search", "/upload", "/manifest".
func ControllerIndex(controller string) string { return "/" + controller }
