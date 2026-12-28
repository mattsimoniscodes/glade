package server

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/storage"
)

func (f signedInFixture) search(t *testing.T, sosl string) (int, []map[string]any, string) {
	t.Helper()
	w := f.request("GET", "search?q="+url.QueryEscape(sosl), "")
	var found struct{ SearchRecords []map[string]any }
	if w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &found); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code, found.SearchRecords, w.Body.String()
}

// Each case runs as an administrator and as a user whose permissions are checked.
func eachSearchUser(t *testing.T, run func(*testing.T, signedInFixture)) {
	for _, name := range []string{"administrator", "signed in"} {
		t.Run(name, func(t *testing.T) {
			f := signedInServer(t, "Standard User", "68.0", 2)
			if name == "administrator" {
				f.actor = ""
			}
			run(t, f)
		})
	}
}

func TestRESTSearchLeavesOutDeletedRecords(t *testing.T) {
	eachSearchUser(t, func(t *testing.T, f signedInFixture) {
		const find = "FIND {Visible} RETURNING Entry__c(Id,Name WHERE Name = 'Visible')"
		if _, rows, body := f.search(t, find); len(rows) != 2 {
			t.Fatalf("before the delete: %s", body)
		}
		if w := f.request("DELETE", "sobjects/Entry__c/"+string(f.visible), ""); w.Code != 204 {
			t.Fatalf("delete: %d %s", w.Code, w.Body)
		}
		_, rows, body := f.search(t, find)
		if len(rows) != 1 || rows[0]["Id"] == string(f.visible) {
			t.Errorf("after the delete: %s", body)
		}
	})
}

func TestRESTSearchReturnsFilledSystemFields(t *testing.T) {
	eachSearchUser(t, func(t *testing.T, f signedInFixture) {
		object := f.s.Org.Objects["Entry__c"]
		row := object.Records[f.visible]
		owner := row.System.OwnerID
		row.System = storage.SystemFields{OwnerID: owner, CreatedByID: owner, LastModifiedByID: owner,
			CreatedDate: "2026-01-02T03:04:05.000+0000", LastModifiedDate: "2026-02-03T04:05:06.000+0000", SystemModstamp: "2026-03-04T05:06:07.000+0000"}
		object.Records[f.visible] = row
		want := map[string]any{"Name": "Visible", "OwnerId": string(owner), "CreatedById": string(owner), "LastModifiedById": string(owner), "IsDeleted": false,
			"CreatedDate": row.System.CreatedDate, "LastModifiedDate": row.System.LastModifiedDate, "SystemModstamp": row.System.SystemModstamp}
		_, rows, body := f.search(t, "FIND {Visible} RETURNING Entry__c(Id,Name,OwnerId,CreatedById,LastModifiedById,IsDeleted,CreatedDate,LastModifiedDate,SystemModstamp WHERE Id = '"+string(f.visible)+"')")
		if len(rows) != 1 {
			t.Fatal(body)
		}
		for name, value := range want {
			if rows[0][name] != value {
				t.Errorf("%s = %v, want %v", name, rows[0][name], value)
			}
		}
	})
}

func TestRESTSearchReturnsParentFields(t *testing.T) {
	eachSearchUser(t, func(t *testing.T, f signedInFixture) {
		users := f.s.Org.Objects["User"]
		owner := f.s.Org.Objects["Entry__c"].Records[f.visible].System.OwnerID
		users.Records[owner].Fields["Username"] = storage.StringValue("owner@example.test")
		_, rows, body := f.search(t, "FIND {Visible} RETURNING Entry__c(Id,Owner.Username WHERE Id = '"+string(f.visible)+"')")
		if len(rows) != 1 {
			t.Fatal(body)
		}
		if parent, ok := rows[0]["Owner"].(map[string]any); !ok || parent["Username"] != "owner@example.test" {
			t.Error(body)
		}
	})
}

func TestRESTSearchRefusesWhatApexRefuses(t *testing.T) {
	eachSearchUser(t, func(t *testing.T, f signedInFixture) {
		for _, tc := range []struct{ sosl, message string }{
			{"FIND {Visible} RETURNING Entry__c(Id LIMIT -1)", "Limit must be a non-negative value"},
			{"FIND {Nothing} RETURNING Entry__c(Id LIMIT -1)", "Limit must be a non-negative value"},
			{"FIND {Visible} RETURNING Entry__c(Id LIMIT 2001)", "Maximum entity limit is 2000"},
			{"FIND {Visible} RETURNING Entry__c(Id) LIMIT 2001", "maximum limit of search results is 2000"},
			{"FIND {Visible} RETURNING Entry__c(Id OFFSET -1)", "SOSL offset should be between 0 and 2000"},
			{"FIND {Visible} RETURNING Entry__c(Id,Id)", "duplicate field selected: Id"},
			{"FIND {V} RETURNING Entry__c(Id)", "search term must be longer than one character"},
		} {
			code, _, body := f.search(t, tc.sosl)
			if code != 400 || !strings.Contains(body, `"message":"`+tc.message) || !strings.Contains(body, "MALFORMED_QUERY") {
				t.Errorf("%s: %d %.200s", tc.sosl, code, body)
			}
		}
		// An administrator gets the general answer for a search that does not parse.
		if code, _, body := f.search(t, "FIND {Visible} RETURNING Entry__c(Id) LIMIT -1"); code < 400 {
			t.Errorf("negative limit of the search: %d %.200s", code, body)
		}
	})
}
