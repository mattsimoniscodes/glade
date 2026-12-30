package flowdrops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glade-sh/glade/internal/automation"
	"github.com/glade-sh/glade/internal/project"
)

// A condition that the save cannot evaluate, and takes for one that does not fit, is
// listed. One that it can evaluate is not.
func TestListNamesConditionsThatCannotBeEvaluated(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sfdx-project.json", `{"packageDirectories":[{"path":"app","default":true}],"sourceApiVersion":"62.0"}`)
	write("app/objects/Widget__c/Widget__c.object-meta.xml", `<CustomObject xmlns="http://soap.sforce.com/2006/04/metadata"><label>Widget</label><pluralLabel>Widgets</pluralLabel><nameField><label>Name</label><type>Text</type></nameField><deploymentStatus>Deployed</deploymentStatus><sharingModel>ReadWrite</sharingModel></CustomObject>`)
	write("app/objects/Widget__c/fields/Stage__c.field-meta.xml", `<CustomField xmlns="http://soap.sforce.com/2006/04/metadata"><fullName>Stage__c</fullName><label>Stage</label><type>Picklist</type><valueSet><valueSetDefinition><value><fullName>Open</fullName><label>Open</label></value></valueSetDefinition></valueSet></CustomField>`)
	flow := func(name, trigger, start string) {
		write("app/flows/"+name+".flow-meta.xml", `<Flow xmlns="http://soap.sforce.com/2006/04/metadata"><apiVersion>62.0</apiVersion><processType>AutoLaunchedFlow</processType><status>Active</status>
<start><object>Widget__c</object><triggerType>`+trigger+`</triggerType><recordTriggerType>Update</recordTriggerType>`+start+`<connector><targetReference>Mark</targetReference></connector></start>
<assignments><name>Mark</name><assignmentItems><assignToReference>$Record.Name</assignToReference><operator>Assign</operator><value><stringValue>marked</stringValue></value></assignmentItems></assignments></Flow>`)
	}
	filter := func(field, operator, value string) string {
		return `<filterLogic>and</filterLogic><filters><field>` + field + `</field><operator>` + operator + `</operator><value><stringValue>` + value + `</stringValue></value></filters>`
	}
	const changed = `<doesRequireRecordChangedToMeetCriteria>true</doesRequireRecordChangedToMeetCriteria>`
	flow("Reads_text", "RecordBeforeSave", filter("Name", "StartsWith", "a"))
	flow("Reads_picklist", "RecordBeforeSave", filter("Stage__c", "EqualTo", "Open"))
	flow("Reads_formula", "RecordBeforeSave", `<filterFormula>ISPICKVAL({!$Record.Stage__c}, "Open")</filterFormula>`)
	flow("Starts_on_picklist", "RecordBeforeSave", filter("Stage__c", "StartsWith", "O"))
	flow("Unknown_function", "RecordBeforeSave", `<filterFormula>NOSUCHFUNCTION({!$Record.Name})</filterFormula>`)
	flow("Changed_to_formula", "RecordBeforeSave", changed+`<filterFormula>ISPICKVAL({!$Record.Stage__c}, "Open")</filterFormula>`)
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := automation.LoadProject(p)
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	for _, part := range List(idx) {
		if part.Effect != automation.DropFlow {
			t.Errorf("%s: effect %s", part.Flow, part.Effect)
		}
		got[part.Flow] += part.Reason
	}
	for name, want := range map[string]string{"Starts_on_picklist": "entry condition", "Unknown_function": "entry formula", "Changed_to_formula": "before an update"} {
		if !strings.Contains(got[name], want) {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
		delete(got, name)
	}
	if len(got) != 0 {
		t.Errorf("listed without need: %v", got)
	}
}
