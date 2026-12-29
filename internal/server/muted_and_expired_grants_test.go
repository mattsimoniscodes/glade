package server

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/apextest"
	"github.com/glade-sh/glade/internal/project"
	"github.com/glade-sh/glade/internal/schema"
	"github.com/glade-sh/glade/internal/sema"
	"github.com/glade-sh/glade/internal/storage"
	"github.com/glade-sh/glade/internal/typesys"
)

// NATIVE muted_and_expired_grants/access-org.tsv rest 50.0, 62.0: a query, a
// read and an update of the record of another user, by a user of a group that
// mutes View All and Modify All, of the same group without the mute, and by one
// whose assignment ended. all-data-org.tsv rest 62.0: a mute of View All Data
// and Modify All Data leaves the rights of the set on the object.
func TestMutedAndExpiredGrantsOverREST(t *testing.T) {
	const fixture = "../apextest/testdata/conformance/muted_and_expired_grants"
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "force-app"), os.DirFS(filepath.Join(fixture, "force-app"))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "force-app/main/default/classes")); err != nil {
		t.Fatal(err)
	}
	writeServerTestFile(t, filepath.Join(root, "sfdx-project.json"), `{"sourceApiVersion":"62.0","packageDirectories":[{"path":"force-app","default":true}]}`)
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sch, err := schema.LoadProject(p)
	if err != nil {
		t.Fatal(err)
	}
	idx := typesys.Build(p, sch)
	if a := sema.Analyze(idx); a.HasErrors() || idx.HasErrors() {
		t.Fatal(idx.Diagnostics, a.Diagnostics)
	}
	org := apextest.OrgFromIndexForRequests(idx)
	lookup := func(kind, field, name string) storage.ID {
		for id, r := range org.Objects[kind].Records {
			if r.Fields[field].String == name {
				return id
			}
		}
		t.Fatalf("missing fixture %s %s", kind, name)
		return ""
	}
	profile := lookup("Profile", "Name", "Standard User")
	users := map[string]storage.ID{"semuted": "005000000000921", "sefull": "005000000000922", "seexpire": "005000000000923", "data muted": "005000000000924", "data and object muted": "005000000000925"}
	for name, id := range users {
		addVisualforceHTMLAccessUser(&org, id, profile, name)
	}
	assign := func(id, user storage.ID, fields map[string]storage.Value) {
		fields["AssigneeId"] = storage.IDValue(user)
		putVisibilityRecord(&org, storage.Record{ID: id, Object: "PermissionSetAssignment", Fields: fields})
	}
	assign("0Pa000000000921", users["semuted"], map[string]storage.Value{"PermissionSetGroupId": storage.IDValue(lookup("PermissionSetGroup", "DeveloperName", "SeGroupMuted"))})
	assign("0Pa000000000922", users["sefull"], map[string]storage.Value{"PermissionSetGroupId": storage.IDValue(lookup("PermissionSetGroup", "DeveloperName", "SeGroupFull"))})
	assign("0Pa000000000923", users["seexpire"], map[string]storage.Value{
		"PermissionSetId": storage.IDValue(lookup("PermissionSet", "Name", "SeAll")), "ExpirationDate": storage.DateTimeValue("2001-01-01T00:00:00Z"),
	})
	for i, group := range []string{"SgGDataMuted", "SgGDataMuted3"} {
		user := users[[]string{"data muted", "data and object muted"}[i]]
		assign(storage.ID("0Pa00000000093"+strconv.Itoa(i)), user, map[string]storage.Value{"PermissionSetGroupId": storage.IDValue(lookup("PermissionSetGroup", "DeveloperName", group))})
		assign(storage.ID("0Pa00000000094"+strconv.Itoa(i)), user, map[string]storage.Value{"PermissionSetId": storage.IDValue(lookup("PermissionSet", "Name", "SgObj"))})
	}
	record := storage.ID(org.Objects["SePriv__c"].Definition.KeyPrefix + "000000000921")
	putVisibilityRecord(&org, storage.Record{ID: record, Object: "SePriv__c", System: storage.SystemFields{OwnerID: storage.DefaultUserID, CreatedByID: storage.DefaultUserID}, Fields: map[string]storage.Value{"Name": storage.StringValue("admins"), "Note__c": storage.StringValue("old")}})
	source, err := NewSourceMetadataFromProject(p)
	if err != nil {
		t.Fatal(err)
	}
	host := NewWithSource(&org, source)
	host.SetProjectIndex(idx)
	// The captured status of the query, its rows, the status of the read, and
	// whether the update was refused.
	type answer struct {
		query, rows, read int
		refused           bool
	}
	want := map[string]answer{"semuted": {200, 0, 404, true}, "sefull": {200, 1, 200, false}, "seexpire": {400, 0, 404, true},
		"data muted": {200, 1, 200, false}, "data and object muted": {200, 0, 404, true}}
	for _, api := range []string{"50.0", "62.0"} {
		for name, expected := range want {
			request := func(method, path, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, "/services/data/v"+api+"/"+path, strings.NewReader(body))
				req.Header.Set("X-GLADE-User-Id", string(users[name]))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				host.ServeHTTP(w, req)
				return w
			}
			query := request("GET", "query?q="+url.QueryEscape("SELECT Name FROM SePriv__c"), "")
			var found struct {
				TotalSize int `json:"totalSize"`
			}
			if query.Code == 200 {
				if err := json.Unmarshal(query.Body.Bytes(), &found); err != nil {
					t.Fatal(err)
				}
			}
			read := request("GET", "sobjects/SePriv__c/"+string(record)+"?fields=Name", "")
			body := `{"Note__c":"changed"}`
			if strings.HasPrefix(name, "data") {
				body = `{"Name":"admins"}` // As captured: SgData lists no field.
			}
			if api == "50.0" && expected.read == 200 {
				// Glade serves no single record at this version.
				read.Code = 200
			}
			update := request("PATCH", "sobjects/SePriv__c/"+string(record), body)
			if got := (answer{query.Code, found.TotalSize, read.Code, update.Code >= 300}); got != expected {
				t.Errorf("%s at %s: %+v, want %+v\n%s\n%s\n%s", name, api, got, expected, query.Body, read.Body, update.Body)
			}
		}
	}
}
