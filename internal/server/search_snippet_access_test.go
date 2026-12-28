package server

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/storage"
	"github.com/glade-sh/glade/internal/vm"
)

// A snippet in user mode comes only from the fields that the row of the same
// search shows. No row has a field that the user may not read: such a field
// answers like one without a match, so nothing tells the two apart.
func TestSearchSnippetLeavesOutUnreadableFields(t *testing.T) {
	limited, admin := limitedSearch(t)
	row := limited.s.Org.Objects["Entry__c"].Records[limited.visible]
	// Secret__c comes before Visible__c, also for the default snippet.
	row.Fields["Secret__c"] = storage.StringValue("Sample of a secret")
	// The schema does not know this field, so nothing grants it.
	row.Fields["Gone__c"] = storage.StringValue("Sample of a removed field")
	// In user mode an administrator needs a grant for a custom field too.
	for id, set := range limited.s.Org.Objects["PermissionSet"].Records {
		if set.Fields["Name"].String == "EntryAdmin" {
			if w := admin.request("POST", "sobjects/PermissionSetAssignment", fmt.Sprintf(`{"PermissionSetId":%q,"AssigneeId":%q}`, id, defaultLocalUserID)); w.Code != 201 {
				t.Fatalf("assign: %d %s", w.Code, w.Body)
			}
		}
	}
	administrator := limited.s.Org.Objects["User"].Records[defaultLocalUserID]
	if administrator.ID == "" {
		t.Fatal("no administrator")
	}
	reader := limited.s.Org.Objects["User"].Records[limited.actor]
	const secret, gone = "Sample of a secret", "Sample of a removed field"
	shown := []any{"Sample", "Sample", "Sample", "Sample", "Sample", "Sample"}
	full := []any{gone, secret, gone, "Sample", gone, gone}
	granted := []any{secret, secret, secret, "Sample", secret, secret}
	for _, tc := range []struct {
		name, api, saved, access string
		user                     storage.Record
		want                     []any
	}{
		{"user mode", "62.0", "", ", AccessLevel.USER_MODE", reader, shown},
		{"user mode, saved at 50", "50.0", "50.0", ", AccessLevel.USER_MODE", reader, shown},
		// Without a row below API 50 the answer of 0.5.4 stays.
		{"user mode, saved at 49", "50.0", "49.0", ", AccessLevel.USER_MODE", reader, full},
		{"default at 68", "68.0", "", "", reader, shown},
		// The default at 62 is system mode. Anonymous Apex may not ask for it.
		{"default at 62", "62.0", "", "", reader, full},
		{"administrator", "68.0", "", ", AccessLevel.USER_MODE", administrator, granted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, err := vm.CompileAnonymousWithOptions(`
Search.SearchResult found = Search.find('FIND {Sample} RETURNING Entry__c(Id WHERE Name = \'Visible\') WITH SNIPPET'`+tc.access+`).get('Entry__c')[0];
System.debug(JSON.serialize(new List<String>{found.getSnippet(), found.getSnippet('Secret__c'), found.getSnippet('SECRET__C'), found.getSnippet('Visible__c'), found.getSnippet('Name'), found.getSnippet('Gone__c')}));`,
				vm.CompileOptions{APIVersion: tc.api})
			if err != nil {
				t.Fatal(err)
			}
			org := *limited.s.Org
			machine := vm.New(nil)
			machine.SetOrg(&org)
			machine.SetCurrentUser(tc.user)
			machine.AnonymousSavedAPIVersion = tc.saved
			result, err := machine.Execute(program)
			if err != nil {
				t.Fatal(err)
			}
			var got []any
			if err := json.Unmarshal([]byte(result.Debug[0]), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The JSON of a found row shows no stored field that the schema does not know.
func TestSearchRowLeavesOutUnknownFields(t *testing.T) {
	limited, _ := limitedSearch(t)
	limited.s.Org.Objects["Entry__c"].Records[limited.visible].Fields["Gone__c"] = storage.StringValue("RemovedText")
	for _, tc := range []struct {
		name, saved, access string
		shown               bool
	}{
		{"user mode", "", ", AccessLevel.USER_MODE", false},
		{"user mode, saved at 50", "50.0", ", AccessLevel.USER_MODE", false},
		// Without a row below API 50 the answer of 0.5.4 stays.
		{"user mode, saved at 49", "49.0", ", AccessLevel.USER_MODE", true},
		{"system mode", "", "", true},
	} {
		program, err := vm.CompileAnonymousWithOptions(`System.debug(JSON.serialize(Search.query('FIND {Sample} RETURNING Entry__c(Id, Visible__c WHERE Name = \'Visible\')'`+tc.access+`)[0][0]));`, vm.CompileOptions{APIVersion: "62.0"})
		if err != nil {
			t.Fatal(err)
		}
		org := *limited.s.Org
		machine := vm.New(nil)
		machine.SetOrg(&org)
		machine.SetCurrentUser(org.Objects["User"].Records[limited.actor])
		machine.AnonymousSavedAPIVersion = tc.saved
		result, err := machine.Execute(program)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if row := result.Debug[0]; strings.Contains(row, "RemovedText") != tc.shown || !strings.Contains(row, "Sample") {
			t.Errorf("%s: %s", tc.name, row)
		}
	}
}
