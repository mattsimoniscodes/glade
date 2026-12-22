package soql

import (
	"testing"

	"github.com/glade-sh/glade/internal/storage"
)

// The seed holds 82 Account and Contact ObjectPermissions rows whose parent
// is a license. The native org lists them from API 63.0 and not at 50.0 or
// 62.0 (standard_permission_set_rows). A query with no version keeps the
// merge-base result, the 119 permission set rows only. Rows on other objects
// are unchanged at every version.
func TestObjectPermissionsLicenseParentsByVersion(t *testing.T) {
	org := storage.NewOrgState()
	storage.EnsureDeterministicPlatformData(&org)
	const scoped = "SELECT Id, ParentId FROM ObjectPermissions WHERE SobjectType IN ('Account', 'Contact')"
	const other = "SELECT Id FROM ObjectPermissions WHERE SobjectType NOT IN ('Account', 'Contact')"
	var others []int
	for _, tc := range []struct {
		api  string
		want int
	}{{"", 119}, {"50.0", 119}, {"62.0", 119}, {"63.0", 201}, {"68.0", 201}} {
		org.APIVersion = tc.api
		got, err := ParseAndExecute(org, scoped)
		if err != nil {
			t.Fatal(err)
		}
		licenses := 0
		for _, record := range got.Records {
			parent := string(record.Fields["ParentId"].ID)
			if len(parent) >= 3 && (parent[:3] == "0PL" || parent[:3] == "100") {
				licenses++
			}
		}
		if len(got.Records) != tc.want || licenses != tc.want-119 {
			t.Errorf("API %q: %d rows, %d license-parented; want %d and %d", tc.api, len(got.Records), licenses, tc.want, tc.want-119)
		}
		rest, err := ParseAndExecute(org, other)
		if err != nil {
			t.Fatal(err)
		}
		others = append(others, len(rest.Records))
	}
	for _, n := range others[1:] {
		if n != others[0] {
			t.Errorf("rows on other objects by version = %v; want the same count", others)
			break
		}
	}
}
