package storage

import (
	"slices"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/project"
)

// The quick test may let a name through that has no row. It must not stop one
// that PermissionToken answers.
func TestPermissionTokenNameCoversEveryAnswer(t *testing.T) {
	profiles := []string{""}
	for _, features := range [][]string{
		{project.StandardFieldEditionDeveloper, project.PlainDeveloperObjectShape},
		{project.StandardFieldEditionDeveloper, "Communities"},
		{project.StandardFieldEditionEnterprise},
	} {
		if profile, known := PermissionCaptureProfile(features); known && !slices.Contains(profiles, profile) {
			profiles = append(profiles, profile)
		}
	}
	if len(profiles) < 2 {
		t.Fatal("no shape has captured permission rows")
	}
	answered := 0
	for _, profile := range profiles {
		for _, object := range []string{"Profile", "permissionset", "User", "Account"} {
			for api := 49; api <= 69; api++ {
				names := []string{"", "Name", "Permissions", "PermissionsNoSuchThing", "permissionsapienabled", "Permission__c", "PermissionsX__c"}
				for name := range ApexPermissionFields(profile, "Profile", max(50, min(api, 68))) {
					names = append(names, name, strings.ToUpper(name))
				}
				for _, name := range names {
					_, present, observed := PermissionToken(profile, object, name, api)
					if !present && !observed {
						continue
					}
					answered++
					if !PermissionTokenName(object, name) {
						t.Fatalf("%s.%s at API %d for %q is answered, but its name is turned away", object, name, api, profile)
					}
				}
			}
		}
	}
	if answered == 0 {
		t.Fatal("no name was answered")
	}
}
