package apextest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/diagnostic"
	"github.com/glade-sh/glade/internal/sema"
)

// TestNestedTypeVisibilityUncoveredShapesKeepBase pins shapes that no native
// row covers at merge-base behavior (F8, MERGE-BASE PIN): the repeat of a
// hidden-type error at a later mention is limited to the read shapes of
// nested_type_visibility/org.tsv (m_v01 `v.y()`, m_v05 `valueOf(e)`, m_v11
// `v == null`), and a hidden or unknown type does not suppress the assignment
// error of its statement (only absent standard objects do:
// standard_object_shape_compile/org.tsv H03, H11). Cases A to E follow the
// review of d122fc419e. Expected sets are the merge-base results (the base repeats the declaration error at
// B and E once more at the same position; the set is compared without repeats).
func TestNestedTypeVisibilityUncoveredShapesKeepBase(t *testing.T) {
	cases := []struct {
		name, body string
		want       []string
	}{
		{"A_write", "V035Vis.Pv v; v = null;", []string{"3:3 GLADESEMA036 Type is not visible: V035Vis.Pv"}},
		{"B_typed_assignment", "Object o = null; V035Vis.Pv v = (V035Vis.Pv) o; Integer i = v;", []string{"3:20 GLADESEMA036 Type is not visible: V035Vis.Pv", "3:63 GLADESEMA018 Illegal assignment from V035Vis.Pv to Integer"}},
		{"C_hidden_mismatched_initializer", "V035Vis.Pv v = 'x';", []string{"3:18 GLADESEMA018 Illegal assignment from String to V035Vis.Pv", "3:3 GLADESEMA036 Type is not visible: V035Vis.Pv"}},
		{"D_unknown_type_initializer", "NoSuchTypeQ f = 1;", []string{"3:19 GLADESEMA018 Illegal assignment from Integer to NoSuchTypeQ", "3:3 GLADESEMA006 Invalid type: NoSuchTypeQ"}},
		{"G_member_write", "V035Vis.Pv v; v.x = 1;", []string{"3:17 GLADESEMA021 method \"m\" references unknown field \"x\" on V035Vis.Pv", "3:3 GLADESEMA036 Type is not visible: V035Vis.Pv"}},
		{"H_nested_block", "V035Vis.Pv v; for (Integer i = 0; i < 1; i++) { v.y(); }", []string{"3:3 GLADESEMA036 Type is not visible: V035Vis.Pv"}},
		{"E_assignment_after_hidden", "Object o = null; V035Vis.Pv v = (V035Vis.Pv) o; Integer i = v;", []string{"3:20 GLADESEMA036 Type is not visible: V035Vis.Pv", "3:63 GLADESEMA018 Illegal assignment from V035Vis.Pv to Integer"}},
	}
	for _, api := range []string{"50.0", "62.0", "68.0"} {
		for _, c := range cases {
			t.Run(api+"/"+c.name, func(t *testing.T) {
				source := "public class ProbeUse {\n static void m() {\n  " + c.body + "\n }\n}\n"
				classes := map[string]string{"V035Vis": nestedVisibilityFixture(t, "classes/V035Vis.cls"), "ProbeUse": source}
				var got []string
				for _, d := range sema.Analyze(nestedVisibilityProject(t, "plain", api, classes)).Diagnostics {
					if d.Severity == diagnostic.Error && d.Range != nil && strings.HasSuffix(d.File, "ProbeUse.cls") {
						got = append(got, fmt.Sprintf("%d:%d %s %s", d.Range.Start.Line, d.Range.Start.Column, d.Code, nativeDiagnosticText(d)))
					}
				}
				slices.Sort(got)
				got = slices.Compact(got)
				if !slices.Equal(got, c.want) {
					t.Errorf("%s: got %q, want %q", c.name, got, c.want)
				}
			})
		}
	}
}

// TestSObjectQueryAssignmentKeepsBaseBesideUncoveredObjects pins at merge-base
// behavior (F8, MERGE-BASE PIN) a mismatched assignment from a static query
// whose object is not an absent-from-declared-shape standard object: an
// undeclared custom object and a reference-only standard object have no row
// (the rows H03 and H11 of standard_object_shape_compile/org.tsv cover only
// shape-absent standard objects), so both errors stay.
func TestSObjectQueryAssignmentKeepsBaseBesideUncoveredObjects(t *testing.T) {
	cases := []struct{ name, body string }{
		{"custom_undeclared_integer", "Integer n = [SELECT Id FROM Ghost__c];"},
		{"custom_undeclared_account", "Account a = [SELECT Id FROM Ghost__c LIMIT 1];"},
		{"reference_only_integer", "Integer n = [SELECT Id FROM AccountPlanObjectiveCategory];"},
	}
	for _, api := range []string{"62.0", "67.0"} {
		for _, c := range cases {
			t.Run(api+"/"+c.name, func(t *testing.T) {
				source := "public class ProbeUse {\n static void m() {\n  " + c.body + "\n }\n}\n"
				classes := map[string]string{"V035Vis": nestedVisibilityFixture(t, "classes/V035Vis.cls"), "ProbeUse": source}
				root := t.TempDir()
				writeFile(t, filepath.Join(root, "sfdx-project.json"), `{"sourceApiVersion":"`+api+`","packageDirectories":[{"path":"force-app","default":true}]}`)
				// A declared custom object makes the project establish which objects exist.
				writeFile(t, filepath.Join(root, "force-app/main/default/objects/Other__c/Other__c.object-meta.xml"),
					`<CustomObject xmlns="http://soap.sforce.com/2006/04/metadata"><label>Other</label><pluralLabel>Others</pluralLabel><deploymentStatus>Deployed</deploymentStatus><sharingModel>ReadWrite</sharingModel><nameField><label>Name</label><type>Text</type></nameField></CustomObject>`)
				meta := "<ApexClass xmlns=\"http://soap.sforce.com/2006/04/metadata\"><apiVersion>" + api + "</apiVersion><status>Active</status></ApexClass>"
				for name, code := range classes {
					writeFile(t, filepath.Join(root, "force-app/main/default/classes", name+".cls"), code)
					writeFile(t, filepath.Join(root, "force-app/main/default/classes", name+".cls-meta.xml"), meta)
				}
				var invalid, assignment bool
				for _, d := range sema.Analyze(loadTestIndex(t, root)).Diagnostics {
					if d.Severity == diagnostic.Error && strings.HasSuffix(d.File, "ProbeUse.cls") {
						invalid = invalid || strings.HasPrefix(nativeDiagnosticText(d), "Invalid type: Schema.")
						assignment = assignment || d.Code == "GLADESEMA018"
					}
				}
				if !invalid || !assignment {
					t.Errorf("want Invalid type and GLADESEMA018, got invalid=%v assignment=%v", invalid, assignment)
				}
			})
		}
	}
}

// TestNamespacedHiddenTypeNamedPositions pins every named row of
// namespace_anonymous_owner/org.tsv (namespaced owner, hidden or invalid type)
// to its native line and column (org.tsv column minus one, see below), API 62.0 and 67.0. The a13 class also repeats
// the hidden-type error at its later `valueOf(v != null)` mention, col 121 by
// the deploy receipt of the six V035OwnProbeT probes (outside oracle run, not a
// committed row); losing that repeat reopened those probes.
func TestNamespacedHiddenTypeNamedPositions(t *testing.T) {
	previous := nestedVisibilityDir
	nestedVisibilityDir = "testdata/conformance/namespace_anonymous_owner"
	defer func() { nestedVisibilityDir = previous }()
	classes := map[string]string{}
	entries, err := os.ReadDir(filepath.Join(nestedVisibilityDir, "classes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".cls") {
			classes[strings.TrimSuffix(e.Name(), ".cls")] = nestedVisibilityFixture(t, "classes/"+e.Name())
		}
	}
	for _, row := range readNestedVisibilityRows(t) {
		if row.Route != "named" || row.Compile != "COMPILE_ERROR" || (row.API != "62.0" && row.API != "67.0") {
			continue
		}
		t.Run(row.API+"/"+row.Case, func(t *testing.T) {
			name := strings.TrimSuffix(filepath.Base(row.Source), ".cls")
			all := map[string]string{name: nestedVisibilityFixture(t, row.Source)}
			for k, v := range classes {
				all[k] = v
			}
			// The org.tsv named columns are one greater than the deploy receipts
			// and Glade's (a13 first error: org.tsv col 57, receipt and Glade 56).
			m := nestedVisibilityPattern.FindStringSubmatch(row.Observed)
			column, _ := strconv.Atoi(m[2])
			want := fmt.Sprintf("line %s col %d: %s", m[1], column-1, m[3])
			var got []string
			for _, d := range sema.Analyze(nestedVisibilityProject(t, "ns", row.API, all)).Diagnostics {
				if d.Severity == diagnostic.Error && d.Range != nil && strings.HasSuffix(d.File, name+".cls") {
					got = append(got, fmt.Sprintf("line %d col %d: %s", d.Range.Start.Line, d.Range.Start.Column, nativeDiagnosticText(d)))
				}
			}
			if !slices.Contains(got, want) {
				t.Errorf("Glade %q lacks native %q", got, want)
			}
			if row.Case == "a13" {
				repeat := "line 1 col 121: Type is not visible: gladens004.V035OwnPub.Pv"
				if !slices.Contains(got, repeat) {
					t.Errorf("a13: Glade %q lacks the later-mention repeat %q", got, repeat)
				}
			}
		})
	}
}
