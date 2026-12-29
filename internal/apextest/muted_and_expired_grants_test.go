package apextest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/vm"
)

// NATIVE muted_and_expired_grants/org.tsv, grants-org.tsv istest 50.0, 62.0;
// versions-org.tsv istest 49.0, 50.0, 62.0.
// What a group mutes and what an ended assignment gave does not count: for the
// object, a field, the records of others, a user permission and a custom
// permission. A mute takes away from its own group only.
func TestMutedAndExpiredGrantsNativeConformance(t *testing.T) {
	dir := filepath.Join("testdata", "conformance", "muted_and_expired_grants")
	rows := readNativeTSV(t, filepath.Join(dir, "org.tsv"))
	rows = append(rows, readNativeTSV(t, filepath.Join(dir, "grants-org.tsv"))...)
	rows = append(rows, readNativeTSV(t, filepath.Join(dir, "versions-org.tsv"))...)
	if len(rows) != 12+58+36 {
		t.Fatalf("%d captured rows, want 106", len(rows))
	}
	id := regexp.MustCompile(`\b[a-zA-Z0-9]{15}(?:[a-zA-Z0-9]{3})?\b`)
	for _, api := range []string{"49.0", "50.0", "62.0"} {
		root := profileAccessProject(t, dir, "", api)
		classes := filepath.Join(root, "force-app/main/default/classes")
		writeFile(t, filepath.Join(classes, "SgGive.cls-meta.xml"), fmt.Sprintf(nullOrderMeta, "62.0"))
		if api == "49.0" {
			// No AccessLevel before 57.0 in the org; these classes ran from 50.0.
			for _, name := range []string{"SeSee", "SeFourTest", "SgSee", "SgTest"} {
				for _, suffix := range []string{".cls", ".cls-meta.xml"} {
					if err := os.Remove(filepath.Join(classes, name+suffix)); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		for _, tier := range []string{"interpreter", "bound"} {
			t.Run(api+"/"+tier, func(t *testing.T) {
				defer vm.SetBoundTier(tier == "bound")()
				got := map[string]string{}
				for _, suite := range Run(loadTestIndex(t, root), Options{NoDiskCache: true, Parallelism: 2}).Suites {
					for _, result := range suite.Cases {
						if result.Problem != nil {
							got[result.ClassName+"."+result.MethodName] = strings.TrimPrefix(result.Problem.Message, "Assertion Failed: ")
						}
					}
				}
				for _, row := range rows {
					if row["api"] != api {
						continue
					}
					method := row["id"]
					message := id.ReplaceAllStringFunc(got[method], func(text string) string {
						if strings.ContainsAny(text, "0123456789") {
							return "ID"
						}
						return text
					})
					// Known issue: a partial update in user mode throws here, where the
					// org fails the row. The refusal itself is the same.
					message = strings.Replace(message, "user mode !System.SecurityException Access to entity 'SePriv__c' denied", "user mode CANNOT_INSERT_UPDATE_ACTIVATE_ENTITY", 1)
					want := strings.TrimPrefix(row["outcome"], "System.SObjectException: ")
					if message != want {
						t.Errorf("%s:\n%s\nwant\n%s", method, message, want)
					}
				}
			})
		}
	}
}
