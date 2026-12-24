package apextest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestJobSharingNativeConformance compares what the jobs of a System.runAs
// block read and write with Salesforce: Queueable, future, batch and scheduled
// jobs and finalizers that Test.stopTest runs inside or after the block or that
// the end of the test runs, with each sharing keyword. gaps.tsv lists the
// observations that differ, with Glade's answer; most of them differ in the
// same way in the block itself (the rows of JsTX and the *Sync methods).
//
// NATIVE job sharing testdata/conformance/job_sharing/org.tsv isTest 50.0, 58.0, 59.0, 62.0, 67.0, 68.0
func TestJobSharingNativeConformance(t *testing.T) {
	dir := filepath.Join("testdata", "conformance", "job_sharing")
	native := map[string]map[string]string{} // api, class.method
	for _, row := range readNativeTSV(t, filepath.Join(dir, "org.tsv")) {
		for _, api := range strings.Split(row["api"], ",") {
			if native[api] == nil {
				native[api] = map[string]string{}
			}
			for _, method := range strings.Split(row["methods"], ",") {
				native[api][row["class"]+"."+method] = row["outcome"]
			}
		}
	}
	gaps := map[string]string{} // api class.method observation
	for _, row := range readNativeTSV(t, filepath.Join(dir, "gaps.tsv")) {
		for _, api := range strings.Split(row["api"], ",") {
			for _, tests := range strings.Fields(row["tests"]) {
				class, methods, _ := strings.Cut(tests, ":")
				for _, method := range strings.Split(methods, ",") {
					gaps[api+" "+class+"."+method+" "+row["observation"]] = row["glade"]
				}
			}
		}
	}
	// The rows of 68.0 are those of 67.0, and those of 58.0 are those of 50.0.
	for _, same := range [][2]string{{"67.0", "68.0"}, {"50.0", "58.0"}} {
		for id, outcome := range native[same[1]] {
			if native[same[0]][id] != outcome {
				t.Errorf("%s: the rows of %s and %s differ", id, same[0], same[1])
			}
		}
	}
	for _, api := range []string{"50.0", "59.0", "62.0", "67.0"} {
		t.Run(api, func(t *testing.T) {
			project := t.TempDir()
			writeFile(t, filepath.Join(project, "sfdx-project.json"), `{"packageDirectories":[{"path":"force-app","default":true}],"sourceApiVersion":"62.0"}`)
			source := filepath.Join(dir, "project")
			if err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				name, err := filepath.Rel(source, path)
				if err == nil {
					writeFile(t, filepath.Join(project, name), strings.ReplaceAll(string(raw), "__API__", api))
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			compared, tests := 0, 0
			for _, suite := range Run(loadTestIndex(t, project), Options{NoDiskCache: true}).Suites {
				for _, test := range suite.Cases {
					id := test.ClassName + "." + test.MethodName
					outcome, found := native[api][id]
					if !found {
						t.Errorf("%s: no native row", id)
						continue
					}
					tests++
					message := "Pass"
					if test.Problem != nil {
						message = test.Problem.Message
					}
					want, got := jobSharingObservations(outcome), jobSharingObservations(message)
					for name := range got {
						if _, found := want[name]; !found {
							t.Errorf("%s: %s = %q, Salesforce has no such observation", id, name, got[name])
						}
					}
					for name, value := range want {
						compared++
						gap, known := gaps[api+" "+id+" "+name]
						switch {
						case known && got[name] == value:
							t.Errorf("%s: %s matches Salesforce now; remove it from gaps.tsv", id, name)
						case got[name] != value && (!known || got[name] != gap):
							t.Errorf("%s: %s = %q, want %q", id, name, got[name], value)
						}
					}
				}
			}
			if tests != len(native[api]) || compared < 5000 {
				t.Errorf("compared %d observations of %d tests, want %d tests", compared, tests, len(native[api]))
			}
		})
	}
}

// jobSharingRecordID is a record id in an exception text, which the probes cut
// off after 70 characters.
var jobSharingRecordID = regexp.MustCompile(`( with id | record ').*`)

// jobSharingObservations reads the lines "name=value" of a probe. Any other
// outcome is one observation. The two runners name an exception differently.
func jobSharingObservations(message string) map[string]string {
	message = strings.ReplaceAll(message, "\n", `\n`)
	_, lines, found := strings.Cut(message, "JSROWS")
	if !found {
		return map[string]string{"outcome": strings.TrimPrefix(message, "System.AsyncException: ")}
	}
	observations := map[string]string{}
	for _, line := range slices.DeleteFunc(strings.Split(lines, `\n`), func(line string) bool { return line == "" }) {
		name, value, _ := strings.Cut(line, "=")
		observations[name] = jobSharingRecordID.ReplaceAllString(value, "$1")
	}
	return observations
}
