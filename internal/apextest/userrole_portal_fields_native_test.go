package apextest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/sema"
	"github.com/glade-sh/glade/internal/vm"
)

// UserRole field availability in a plain Developer org.
//
// Rule: UserRole.PortalRole does not exist when all of these hold:
//   - the object is UserRole and the field is PortalRole;
//   - the project declares the plain Developer scratch definition
//     (edition Developer, no features, no settings);
//   - the source API is 50.0 through 68.0.
//
// The same rule covers every field the storage policy lists as absent from
// the plain Developer shape (plain_developer_absent); the five permission
// fields have their own capture, checked by
// TestPlainDeveloperAbsentPermissionFieldsNativeConformance.
//
// Then a static query that selects it, filters on it or reaches it through
// User.UserRole fails to compile with "No such column 'PortalRole' on entity
// 'UserRole'", dot access fails with "Variable does not exist: PortalRole",
// and the dynamic query, SObject.get and describe routes see no such field.
// PortalType, PortalAccountId and PortalAccountOwnerId stay. An unknown org
// shape (no scratch definition) and a Developer definition with features
// keep merge-base behavior: no row shows them.
const userRolePortalBehavior = "userrole_portal_fields_plain_developer"

func userRolePortalAPIs() []string {
	var apis []string
	for major := 50; major <= 68; major++ {
		apis = append(apis, fmt.Sprintf("%d.0", major))
	}
	return apis
}

// userRolePortalAnonymous answers one anonymous case in the notation of the
// capture's outcome column: the compile message, the debug lines carrying
// the capture's marker (such as "UR|"), or "ok" for a run that printed none.
func userRolePortalAnonymous(f *routeRowsFixture, file, marker string) (bool, string) {
	f.t.Helper()
	source := f.anonymousSource(file)
	if errs := f.anonymousDiagnostics(source); len(errs) > 0 {
		return false, routeRowsDiagnosticText(errs[0])
	}
	program, err := vm.CompileAnonymousWithOptions(source, vm.CompileOptions{APIVersion: f.api})
	if err != nil {
		return false, err.Error()
	}
	machine := f.machine()
	machine.SetSOAPExecuteAnonymous(true)
	result, err := machine.Execute(program)
	if err != nil {
		return true, api68RuntimeErrorText(err)
	}
	var lines []string
	for _, line := range result.Debug {
		if _, payload, ok := strings.Cut(line, marker); ok {
			lines = append(lines, marker+payload)
		}
	}
	if len(lines) == 0 {
		return true, "ok"
	}
	return true, strings.Join(lines, "\n")
}

// userRolePortalWithoutAuditPair drops CreatedById and CreatedDate from
// Glade's describe inventory. The native inventory has neither; Glade adds
// both to every object's describe (ensureCoreSystemFields). That audit-field
// gap is a separate behavior and stays at merge base here, pinned by
// requiring Glade to still list both.
func userRolePortalWithoutAuditPair(t *testing.T, inventory string) string {
	t.Helper()
	prefix, list, ok := strings.Cut(inventory, "|inventory|")
	if !ok {
		return inventory
	}
	var kept []string
	audit := 0
	for _, name := range strings.Split(list, ",") {
		if name == "CreatedById" || name == "CreatedDate" {
			audit++
			continue
		}
		kept = append(kept, name)
	}
	if audit != 2 {
		t.Errorf("merge base lists CreatedById and CreatedDate in the UserRole describe; Glade %q", inventory)
	}
	return prefix + "|inventory|" + strings.Join(kept, ",")
}

// Every anonymous and @IsTest row of the capture, at each API 50.0-68.0.
//
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:2-20 anonymous 50.0-68.0 (describe inventory, no PortalRole)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:21-39 anonymous 50.0-68.0 (static SELECT PortalRole rejected, positions.tsv 1:23)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:40-58 anonymous 50.0-68.0 (static PortalType, PortalAccountId, PortalAccountOwnerId accepted)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:59-77 anonymous 50.0-68.0 (WHERE PortalRole rejected, 1:23)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:78-96 anonymous 50.0-68.0 (User.UserRole.PortalRole rejected, 1:19)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:97-115 anonymous 50.0-68.0 (r.PortalRole: Variable does not exist, 2:14)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:116-134 anonymous 50.0-68.0 (Database.query PortalRole: QueryException)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:135-153 anonymous 50.0-68.0 (Database.query PortalType: rows)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:154-172 anonymous 50.0-68.0 (get('PortalRole'): SObjectException)
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/userrole_portal_fields_plain_developer/org.tsv:173-210 istest 50.0-68.0 (dynamic PortalRole QueryException; hasRole=false, hasType=true)
func TestUserRolePortalFieldsNativeConformance(t *testing.T) {
	dir := filepath.Join("testdata", "conformance", userRolePortalBehavior)
	cases := readNativeTSV(t, filepath.Join(dir, "cases.tsv"))
	rows := readRouteRows(t, dir)
	positions := routeRowsPositions(t, dir)
	for _, api := range userRolePortalAPIs() {
		t.Run(api, func(t *testing.T) {
			f := newRouteRowsFixture(t, dir, api)
			if errs := f.projectErrors(); len(errs) > 0 {
				t.Fatalf("native saved the project: %v", errs)
			}
			istest := map[string]string(nil)
			for _, c := range cases {
				row := routeRowFor(t, rows, c["id"], api)
				cite := row.cite(userRolePortalBehavior, dir)
				want := row.fields["outcome"]
				if c["route"] == "istest" {
					if istest == nil {
						istest = f.istest(c["file"])
					}
					for method, answer := range nativeTestMethods(want) {
						if istest[method] != answer {
							t.Errorf("%s %s\nGlade  %q\nnative %q", cite, method, istest[method], answer)
						}
					}
					continue
				}
				wantCompiled := row.fields["compiled"] == "True"
				compiled, got := userRolePortalAnonymous(f, c["file"], "UR|")
				if c["id"] == "ur_inventory" {
					got = userRolePortalWithoutAuditPair(t, got)
				}
				if !wantCompiled {
					// executeAnonymous prints the compile problem after a blank line.
					want = strings.TrimPrefix(want, "\n")
					got = strings.TrimPrefix(got, "\n")
				}
				if compiled != wantCompiled || got != want {
					t.Errorf("%s\nGlade  compiled=%v %q\nnative compiled=%v %q", cite, compiled, got, wantCompiled, want)
					continue
				}
				if carets := positions[c["id"]+"/"+api]; len(carets) > 0 && !compiled {
					if got := routeRowsDiagnosticPosition(f.anonymousDiagnostics(f.anonymousSource(c["file"]))[0]); got != carets[0] {
						t.Errorf("%s (positions.tsv)\nGlade caret %s\nnative caret %s", cite, got, carets[0])
					}
				}
			}
		})
	}
}

// The class deploy route: a saved class with the static query and the dot
// access fails to save in the plain Developer shape.
//
// NATIVE userrole_portal_fields_plain_developer internal/apextest/testdata/conformance/g3fix_ledger/deployment_companions/diagnostics.jsonl:9-10 deploy 50.0-68.0
// (the archived default-shape deployment of a class with the same query and
// dot access; the static query row above is the same rejection anonymously).
func TestUserRolePortalFieldsClassDeployRoute(t *testing.T) {
	dir := filepath.Join("testdata", "conformance", userRolePortalBehavior)
	for _, api := range []string{"50.0", "66.0", "67.0", "68.0"} {
		t.Run(api, func(t *testing.T) {
			f := newRouteRowsFixture(t, dir, api, func(root string) {
				writeFile(t, filepath.Join(root, "force-app/main/default/classes/RolePortalReader.cls"), `public class RolePortalReader {
    public static String describeRole(Id roleId) {
        UserRole r = [SELECT Id, PortalType, PortalRole FROM UserRole WHERE Id = :roleId];
        return r.PortalType + '/' + r.PortalRole;
    }
}`)
				writeFile(t, filepath.Join(root, "force-app/main/default/classes/RolePortalReader.cls-meta.xml"), "<ApexClass><apiVersion>"+api+"</apiVersion><status>Active</status></ApexClass>")
			})
			var messages []string
			for _, d := range f.projectErrors() {
				messages = append(messages, routeRowsDiagnosticText(d))
			}
			joined := strings.Join(messages, "\n")
			if !strings.Contains(joined, "No such column 'PortalRole' on entity 'UserRole'") {
				t.Errorf("class with static PortalRole query saved; diagnostics %q", joined)
			}
		})
	}
}

// Boundaries no row covers keep merge-base behavior: the field resolves.
//   - no scratch definition (unknown org shape), for PortalRole and for
//     PermissionSet.PermissionsViewProductLimits;
//   - a Developer definition that enables a feature (Communities), for both
//     and for the User portal fields.
func TestUserRolePortalFieldsMergeBaseBoundaries(t *testing.T) {
	dir := filepath.Join("testdata", "conformance", userRolePortalBehavior)
	roleQuery := "List<UserRole> rows = [SELECT Id, PortalType, PortalRole FROM UserRole LIMIT 1];"
	userQuery := "List<User> rows = [SELECT Id, PortalRole, IsPortalEnabled FROM User LIMIT 1];"
	permissionQuery := "List<PermissionSet> rows = [SELECT Id, PermissionsViewProductLimits FROM PermissionSet LIMIT 1];"
	for _, api := range []string{"50.0", "66.0", "67.0", "68.0"} {
		for _, tc := range []struct {
			name, definition, source string
		}{
			{"unknown-shape", "", roleQuery},
			{"developer-communities", `{"edition":"Developer","features":["Communities"]}`, roleQuery},
			{"unknown-shape-user", "", userQuery},
			{"developer-communities-user", `{"edition":"Developer","features":["Communities"]}`, userQuery},
			{"unknown-shape-permission", "", permissionQuery},
			{"developer-communities-permission", `{"edition":"Developer","features":["Communities"]}`, permissionQuery},
		} {
			t.Run(api+"/"+tc.name, func(t *testing.T) {
				f := newRouteRowsFixture(t, dir, api, func(root string) {
					path := filepath.Join(root, "config/project-scratch-def.json")
					if tc.definition != "" {
						writeFile(t, path, tc.definition)
					} else if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				})
				if diagnostics := sema.AnalyzeAnonymous(f.index, tc.source, api).Diagnostics; len(diagnostics) > 0 {
					t.Errorf("merge base compiles %q; Glade %v", tc.source, diagnostics)
				}
			})
		}
	}
}

// The other plain_developer_absent fields, captured in the same plain
// Developer shape: PermissionsViewProductLimits on PermissionSet, Profile,
// MutingPermissionSet and UserPermissionAccess, and
// MaximumPermissionsViewProductLimits on PermissionSetLicense.
//
// NATIVE plain_developer_absent_permission_fields internal/apextest/testdata/conformance/plain_developer_absent_permission_fields/org.tsv:2-20 anonymous 50.0-68.0 (PermissionSet static rejected, positions.tsv 1:28)
// NATIVE plain_developer_absent_permission_fields internal/apextest/testdata/conformance/plain_developer_absent_permission_fields/org.tsv:21-39 anonymous 50.0-68.0 (Profile static rejected, 1:22)
// NATIVE plain_developer_absent_permission_fields internal/apextest/testdata/conformance/plain_developer_absent_permission_fields/org.tsv:40-58 anonymous 50.0-68.0 (MutingPermissionSet static rejected, 1:34)
// NATIVE plain_developer_absent_permission_fields internal/apextest/testdata/conformance/plain_developer_absent_permission_fields/org.tsv:59-77 anonymous 50.0-68.0 (UserPermissionAccess static rejected, 1:35)
// NATIVE plain_developer_absent_permission_fields internal/apextest/testdata/conformance/plain_developer_absent_permission_fields/org.tsv:78-96 anonymous 50.0-68.0 (PermissionSetLicense static rejected, 1:35)
// NATIVE plain_developer_absent_permission_fields internal/apextest/testdata/conformance/plain_developer_absent_permission_fields/org.tsv:97-115 anonymous 50.0-68.0 (PermissionSet dot access: Variable does not exist, 2:14)
// NATIVE plain_developer_absent_permission_fields internal/apextest/testdata/conformance/plain_developer_absent_permission_fields/org.tsv:116-134 anonymous 50.0-68.0 (PermissionSet describe lacks the field)
func TestPlainDeveloperAbsentPermissionFieldsNativeConformance(t *testing.T) {
	const behavior = "plain_developer_absent_permission_fields"
	dir := filepath.Join("testdata", "conformance", behavior)
	cases := readNativeTSV(t, filepath.Join(dir, "cases.tsv"))
	rows := readRouteRows(t, dir)
	positions := routeRowsPositions(t, dir)
	for _, api := range userRolePortalAPIs() {
		t.Run(api, func(t *testing.T) {
			f := newRouteRowsFixture(t, dir, api, func(root string) {
				if err := os.MkdirAll(filepath.Join(root, "force-app"), 0o755); err != nil {
					t.Fatal(err)
				}
			})
			for _, c := range cases {
				row := routeRowFor(t, rows, c["id"], api)
				cite := row.cite(behavior, dir)
				want := row.fields["outcome"]
				wantCompiled := row.fields["compiled"] == "True"
				compiled, got := userRolePortalAnonymous(f, c["file"], "PA|")
				if !wantCompiled {
					want = strings.TrimPrefix(want, "\n")
					got = strings.TrimPrefix(got, "\n")
				}
				if compiled != wantCompiled || got != want {
					t.Errorf("%s\nGlade  compiled=%v %q\nnative compiled=%v %q", cite, compiled, got, wantCompiled, want)
					continue
				}
				if carets := positions[c["id"]+"/"+api]; len(carets) > 0 && !compiled {
					if got := routeRowsDiagnosticPosition(f.anonymousDiagnostics(f.anonymousSource(c["file"]))[0]); got != carets[0] {
						t.Errorf("%s (positions.tsv)\nGlade caret %s\nnative caret %s", cite, got, carets[0])
					}
				}
			}
		})
	}
}
