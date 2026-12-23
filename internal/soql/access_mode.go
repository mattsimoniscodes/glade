package soql

import (
	"errors"
	"strings"

	"github.com/glade-sh/glade/internal/apexversion"
)

// SecurityEnforcedRemovedMessage is the error for WITH SECURITY_ENFORCED from
// API 67, in a top-level or a child query.
const SecurityEnforcedRemovedMessage = "WITH SECURITY_ENFORCED is no longer supported, use WITH USER_MODE instead."

// ErrSemiJoinAccessMode marks a syntax error that Apex reports with the same
// text for an inline and a dynamic query.
var ErrSemiJoinAccessMode = errors.New("soql: access mode in a semi-join")

// AccessModeError returns the native error for an access mode the query may
// not use at the source API version, or an empty string. An unknown object or
// field in the query is reported before it.
// NATIVE soql_nested_access_mode/org.tsv anonymous and istest 50.0-68.0
func AccessModeError(query Query, apiVersion string) string {
	enforced, child := strings.EqualFold(query.SecurityMode, "SECURITY_ENFORCED"), ""
	var visit func([]ChildQuery)
	visit = func(children []ChildQuery) {
		for _, item := range children {
			mode := strings.ToUpper(item.Query.SecurityMode)
			enforced = enforced || mode == "SECURITY_ENFORCED"
			if child == "" {
				child = mode
			}
			visit(item.Query.ChildQueries)
		}
	}
	visit(query.ChildQueries)
	if enforced && apexversion.Enabled(apiVersion, apexversion.SecureDefaults) {
		return SecurityEnforcedRemovedMessage
	}
	if child != "" {
		return "WITH " + child + " clause is only supported on top-level queries"
	}
	return ""
}
