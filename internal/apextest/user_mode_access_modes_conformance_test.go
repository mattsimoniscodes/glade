package apextest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/sema"
)

// Access checks of queries by a System.runAs user who cannot read some fields:
// aggregate functions, every clause position and the USER_MODE, SYSTEM_MODE,
// SECURITY_ENFORCED and default modes, through static SOQL, Database.query,
// Database.countQuery and the AccessLevel forms. Ag7Text runs the 104 query
// shapes of user_mode_inaccessible_shapes as Database.query with WITH USER_MODE
// in the text. See testdata/conformance/user_mode_access_modes/RUN-FACTS.txt.
func TestUserModeAccessModesNativeConformance(t *testing.T) {
	dir := filepath.Join("testdata", "conformance", "user_mode_access_modes")
	rows := readReleaseGateTSV(t, filepath.Join(dir, "org.tsv"), "apis,class,case,observation")
	for _, api := range []string{"50.0", "56.0", "57.0", "60.0", "61.0", "62.0", "63.0", "67.0", "68.0"} {
		major := strings.TrimSuffix(api, ".0")
		runConformanceAPIVersion(t, api, func(t *testing.T) {
			want := map[string]map[string]string{}
			for _, row := range rows {
				for _, v := range strings.Split(row[0], " ") {
					if _, err := strconv.Atoi(v); err != nil {
						t.Fatalf("bad API list %q", row[0])
					}
					if v != major {
						continue
					}
					if want[row[1]] == nil {
						want[row[1]] = map[string]string{}
					}
					want[row[1]][row[2]] = row[3]
				}
			}
			for _, class := range userModeAccessClasses {
				if !strings.Contains(userModeAccessCaptured(class), major) {
					continue
				}
				cases := want[class]
				if len(cases) == 0 {
					t.Fatalf("no native rows for %s at %s", class, api)
				}
				t.Run(class, func(t *testing.T) {
					root := inaccessibleShapesProject(t, dir, api)
					// A class not captured at this version is left out: static
					// WITH SECURITY_ENFORCED does not compile at 67 and 68.
					for _, other := range userModeAccessClasses {
						if strings.Contains(userModeAccessCaptured(other), major) {
							continue
						}
						for _, suffix := range []string{".cls", ".cls-meta.xml"} {
							if err := os.Remove(filepath.Join(root, "force-app", "main", "default", "classes", other+suffix)); err != nil {
								t.Fatal(err)
							}
						}
					}
					index := loadTestIndex(t, root)
					if analysis := sema.Analyze(index); index.HasErrors() || analysis.HasErrors() {
						t.Fatalf("native source diagnostics: %v %v", index.Diagnostics, analysis.Diagnostics)
					}
					report := Run(index, Options{SelectedClasses: []string{class}, NoDiskCache: true, Parallelism: 1})
					if len(report.Suites) != 1 {
						t.Fatalf("expected fixture class: %+v", report.Summary())
					}
					got := map[string]string{}
					for _, c := range report.Suites[0].Cases {
						if c.Problem == nil {
							t.Fatalf("%s: missing capture assertion", c.MethodName)
						}
						_, body, found := strings.Cut(c.Problem.Message, "CAPTURE\n")
						if !found {
							t.Fatalf("%s: %s: %s", c.MethodName, c.Problem.Type, c.Problem.Message)
						}
						for _, line := range strings.Split(body, "\n") {
							if key, value, ok := strings.Cut(line, "="); ok {
								got[key] = value
							}
						}
					}
					var diff []string
					for key, value := range cases {
						// Named open gaps under WITH SECURITY_ENFORCED, API
						// 50 to 62, left as on the base: Glade answers a denied
						// SUM or MAX argument (sum*, relmax) that Salesforce
						// refuses, words a denied relationship field differently
						// (rel*, okrel*) and refuses an ORDER BY that Salesforce
						// answers (ord_seq).
						if major != "67" && major != "68" && openEnforcedGap[class+"/"+key] {
							continue
						}
						// Open gap: the SECURITY_ENFORCED forms of Ag7Dot.
						if class == "Ag7Dot" && strings.HasSuffix(key, "_eq") {
							continue
						}
						if got[key] != value {
							diff = append(diff, fmt.Sprintf("%s\n  native=%s\n  Glade =%s", key, value, got[key]))
						}
					}
					if len(diff) != 0 {
						t.Fatalf("%d of %d differ:\n%s", len(diff), len(cases), strings.Join(diff, "\n"))
					}
				})
			}
		})
	}
}

var userModeAccessClasses = []string{"Ag7Text", "Ag7Agg", "Ag7Mode", "Ag7Binds", "Ag7Loc", "Ag7LocA", "Ag7Admin", "Ag7AdminPs", "Ag7Dot"}

// userModeAccessCaptured lists the major API versions captured for a class.
func userModeAccessCaptured(class string) string {
	switch class {
	case "Ag7Text", "Ag7Agg", "Ag7Mode":
		return "50 56 60 61 62 67 68"
	case "Ag7Loc", "Ag7LocA":
		return "50 57 60 61 62 63 67 68"
	case "Ag7Dot":
		return "50 61 62 68"
	}
	return "50 57 60 61 62"
}

var openEnforcedGap = map[string]bool{
	"Ag7Mode/ord_seq":      true,
	"Ag7Mode/sum_seq":      true,
	"Ag7Mode/max_seq":      true,
	"Ag7Mode/rel_seq":      true,
	"Ag7Admin/sum_es":      true,
	"Ag7Admin/sum_eq":      true,
	"Ag7Admin/oksum_es":    true,
	"Ag7Admin/oksum_eq":    true,
	"Ag7Admin/rel_es":      true,
	"Ag7Admin/rel_eq":      true,
	"Ag7Admin/okrel_es":    true,
	"Ag7Admin/okrel_eq":    true,
	"Ag7Admin/relw_es":     true,
	"Ag7Admin/relw_eq":     true,
	"Ag7Admin/relmax_eq":   true,
	"Ag7AdminPs/sum_es":    true,
	"Ag7AdminPs/sum_eq":    true,
	"Ag7AdminPs/oksum_es":  true,
	"Ag7AdminPs/oksum_eq":  true,
	"Ag7AdminPs/rel_es":    true,
	"Ag7AdminPs/rel_eq":    true,
	"Ag7AdminPs/okrel_es":  true,
	"Ag7AdminPs/okrel_eq":  true,
	"Ag7AdminPs/relw_es":   true,
	"Ag7AdminPs/relw_eq":   true,
	"Ag7AdminPs/relmax_eq": true,
}
