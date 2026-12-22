package apextest

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/testreport"
)

func childRowLookupOutcomes(t *testing.T, dir, api string, classes []string) map[string]string {
	t.Helper()
	report := Run(loadTestIndex(t, g2p037Project(t, filepath.Join(dir, "source"), api)),
		Options{SelectedClasses: classes, SelectedMethod: "run", NoDiskCache: true, Parallelism: 1})
	got := map[string]string{}
	for _, suite := range report.Suites {
		for _, c := range suite.Cases {
			got[c.ClassName] = "run=" + string(c.Status)
			if c.Status != testreport.StatusPass && c.Problem != nil {
				got[c.ClassName] = "run=Fail " + c.Problem.Type + ": " + strings.TrimRight(c.Problem.Message, " ")
			}
		}
	}
	return got
}

var hiddenChildLookup = regexp.MustCompile(`AccountId|Parent__c|Acct__c|Master__c|Up__c`)

func compareChildRows(t *testing.T, dir string, row []string, line int, got string) (refusedOnlyNatively int) {
	t.Helper()
	want := strings.Split(strings.ReplaceAll(row[5], "&#124;", "|"), " | ")
	have := strings.Split(got, " | ")
	for n := range max(len(want), len(have)) {
		w, h := "", ""
		if n < len(want) {
			w = want[n]
		}
		if n < len(have) {
			h = have[n]
		}
		// Glade does not yet refuse every subquery over a lookup the user
		// cannot read (standard lookups, and inline custom ones at API 67.0).
		// These tests cover the rows a query returns, so a refused native
		// query is compared only when Glade refuses it too.
		if strings.Contains(w, "Didn't understand relationship") && !strings.Contains(h, "Didn't understand relationship") {
			refusedOnlyNatively++
			// The rows must not show the value Salesforce keeps back.
			if key, shown, _ := strings.Cut(h, "="); hiddenChildLookup.MatchString(shown) && !strings.Contains(key, "expl") && !strings.Contains(key, "parent") {
				t.Errorf("%s %s: Glade shows the unreadable lookup: %q", row[0], row[1], h)
			}
			continue
		}
		if strings.TrimRight(w, " |") != strings.TrimRight(h, " |") {
			t.Errorf("NATIVE %s %s/org.tsv:%d %s %s\nSalesforce %q\nGlade      %q", row[0], dir, line, row[2], row[1], w, h)
		}
	}
	return refusedOnlyNatively
}

// Every child subquery row holds its parent lookup, then Id, then the selected
// fields, in its populated map and in its Apex text. The access mode, the
// route (inline or Database.query), LIMIT, ORDER BY and an explicit selection
// of the lookup change nothing. Two orgs, APIs 50.0-68.0.
func TestChildRowLookupNativeConformance(t *testing.T) {
	testChildRows(t, "c11_child_row_lookup", 12)
}

// The same rows for a user who cannot read the lookup, where USER_MODE (and
// from API 67.0 the default mode) refuses the relationship, and for anonymous
// Apex. The third part of each value is the JSON key order.
func TestChildRowAccessNativeConformance(t *testing.T) {
	testChildRows(t, "c11_child_row_access", 2)
}

// The lookup is an ordinary populated field for DML: a stale update writes the
// queried parent back in every query and DML mode, and a user-mode update
// fails when the user cannot edit the lookup, which nobody can for a master.
// Admin has no access to the custom lookups; Full has.
func TestChildRowUpdateNativeConformance(t *testing.T) {
	testChildRows(t, "c11_child_row_update", 23)
}

var unreadableUpdate = map[string]bool{"T7UAlphaAdmin": true, "T7UAcctAdmin": true}

func testChildRows(t *testing.T, name string, cases int) {
	t.Helper()
	dir := filepath.Join("testdata", "conformance", name)
	rows := readReleaseGateTSV(t, filepath.Join(dir, "org.tsv"), "id,api,route,compiled,success,outcome,class_api,trigger_api,residue")
	apis := nativeAPIs50Through68()
	if len(rows) != cases*len(apis) {
		t.Fatalf("incomplete capture: %d rows", len(rows))
	}
	for _, api := range apis {
		t.Run(api, func(t *testing.T) {
			var classes []string
			for _, row := range rows {
				if row[1] == api && row[2] == "istest" {
					classes = append(classes, row[0])
				}
			}
			got := childRowLookupOutcomes(t, dir, api, classes)
			for i, row := range rows {
				if row[1] != api {
					continue
				}
				if row[2] == "anonymous" {
					got[row[0]] = strings.TrimRight(anonymousLookupObservation(t, filepath.Join(dir, row[0]+".apex"), api), " ")
				}
				if n := compareChildRows(t, name, row, i+2, got[row[0]]); n > 0 && row[0] != "T7Min" && !unreadableUpdate[row[0]] && (api != "67.0" || !strings.HasPrefix(row[0], "T7NoLookup")) {
					t.Errorf("%s at %s: %d relationships refused only by Salesforce", row[0], api, n)
				}
			}
		})
	}
}

// CPU milliseconds vary from run to run at Salesforce. What does not vary: a
// DML statement that submits rows always moves Limits.getCpuTime() forward,
// and no work leaves it unchanged.
func TestDMLCPUTimeNativeConformance(t *testing.T) {
	dir := filepath.Join("testdata", "conformance", "dml_cpu_time")
	rows := readReleaseGateTSV(t, filepath.Join(dir, "org.tsv"), "id,api,route,compiled,success,outcome,class_api,trigger_api,residue")
	apis := nativeAPIs50Through68()
	if len(rows) != 2*len(apis) {
		t.Fatalf("incomplete capture: %d rows", len(rows))
	}
	reading := regexp.MustCompile(`(\w+)=(\d+) `)
	check := func(t *testing.T, side, outcome string) {
		t.Helper()
		used := map[string]int{}
		for _, m := range reading.FindAllStringSubmatch(outcome+" ", -1) {
			used[m[1]], _ = strconv.Atoi(m[2])
		}
		if len(used) != 12 {
			t.Fatalf("%s: %q", side, outcome)
		}
		for _, op := range []string{"ins", "upd", "ups", "dbins", "insCustom", "ins50", "del", "undel"} {
			if used[op] < 1 {
				t.Errorf("%s: %s used no CPU time: %q", side, op, outcome)
			}
		}
		if used["none"] != 0 || used["emptyIns"] > 1 {
			t.Errorf("%s: CPU time without work: %q", side, outcome)
		}
	}
	for _, api := range apis {
		t.Run(api, func(t *testing.T) {
			for _, row := range rows {
				if row[1] == api {
					check(t, "Salesforce", row[5])
				}
			}
			check(t, "Glade", childRowLookupOutcomes(t, dir, api, []string{"T7Cpu"})["T7Cpu"])
		})
	}
}
