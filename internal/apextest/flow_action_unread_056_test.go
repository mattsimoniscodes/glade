package apextest

import (
	"fmt"
	"strings"
	"testing"
)

// unreadActionFlow calls ActEcho or ActWrap with one value, after the save of a FiTrig__c
// of that kind, or from Apex when kind starts with Auto.
func unreadActionFlow(files map[string]string, kind, class, input, value, more string) {
	start := `<filterLogic>and</filterLogic><filters><field>Kind__c</field><operator>EqualTo</operator><value><stringValue>` + kind + `</stringValue></value></filters><object>FiTrig__c</object><recordTriggerType>Create</recordTriggerType><triggerType>RecordAfterSave</triggerType>`
	if len(kind) > 4 && kind[:4] == "Auto" {
		start = ""
	}
	files[summaryRoot+"flows/Un_"+kind+".flow-meta.xml"] = `<Flow` + summaryNS + `<apiVersion>62.0</apiVersion><label>Un_` + kind + `</label><processType>AutoLaunchedFlow</processType><status>Active</status><start>` + flowAt + `<connector><targetReference>Call</targetReference></connector>` + start + `</start><actionCalls><name>Call</name><label>Call</label>` + flowAt + class + `<inputParameters><name>` + input + `</name><value>` + value + `</value></inputParameters></actionCalls>` + more + `</Flow>`
}

// An input of an action whose value Glade cannot read fails the element with the flow,
// the input and the resource named, for every kind of parameter, and the method does not
// run. Up to 0.5.5 the method got null. The record-triggered routes remain uncaptured.
// Values that Glade has a reader for arrive, and an empty value stays null.
func TestFlowActionInputsAreNeverSilentlyNull(t *testing.T) {
	files := flowActionInputFiles(t)
	delete(files, summaryRoot+"classes/FcInvoke.cls")
	delete(files, summaryRoot+"classes/FcInvoke.cls-meta.xml")
	files[summaryRoot+"labels/CustomLabels.labels-meta.xml"] = `<CustomLabels` + summaryNS + `<labels><fullName>Here</fullName><language>en_US</language><protected>false</protected><shortDescription>Here</shortDescription><value>from the label</value></labels></CustomLabels>`
	saveRepairSource(files, "classes/ActEcho.cls", "ApexClass", `public class ActEcho { public static List<String> got = new List<String>(); @InvocableMethod public static void run(List<String> vals) { got.addAll(vals); } }`)
	saveRepairSource(files, "classes/ActWrap.cls", "ApexClass", `public class ActWrap { public class Req { @InvocableVariable public String text; } @InvocableMethod public static void run(List<Req> vals) { for (Req one : vals) ActEcho.got.add(one.text); } }`)
	const echo, wrap = `<actionName>ActEcho</actionName><actionType>apex</actionType>`, `<actionName>ActWrap</actionName><actionType>apex</actionType>`
	const email = `<actionName>emailSimple</actionName><actionType>emailSimple</actionType><inputParameters><name>emailAddresses</name><value><stringValue>a@example.com</stringValue></value></inputParameters><inputParameters><name>emailBody</name><value><stringValue>b</stringValue></value></inputParameters>`
	ref := func(name string) string { return `<elementReference>` + name + `</elementReference>` }
	formula := func(text string) string {
		return `<formulas><name>f</name><dataType>String</dataType><expression>` + text + `</expression></formulas>`
	}
	variable := func(value string) string {
		return `<variables><name>v</name><dataType>String</dataType><isCollection>false</isCollection><isInput>false</isInput><isOutput>false</isOutput>` + value + `</variables>`
	}
	body, want := "", make(map[string]string)
	for _, c := range []struct{ kind, class, input, value, more, unread, want string }{
		{"Session", echo, "vals", ref("$Api.Session_ID"), "", "$Api.Session_ID", ""},
		{"SessionWrap", wrap, "text", ref("$Api.Session_ID"), "", "$Api.Session_ID", ""},
		{"SessionFormula", echo, "vals", ref("f"), formula(`"a" &amp; {!$Api.Session_ID}`), "$Api.Session_ID", ""},
		{"SessionDefault", echo, "vals", ref("v"), variable(`<value><elementReference>$Api.Session_ID</elementReference></value>`), "$Api.Session_ID", ""},
		{"SessionEmail", email, "emailSubject", ref("$Api.Session_ID"), "", "$Api.Session_ID", ""},
		{"NoLabel", echo, "vals", ref("$Label.Nowhere"), "", "$Label.Nowhere", ""},
		{"Label", echo, "vals", ref("$Label.Here"), "", "", "'from the label'"},
		{"LabelFormula", echo, "vals", ref("f"), formula(`{!$Label.Here} &amp; "!"`), "", "'from the label!'"},
		{"Organization", echo, "vals", ref("$Organization.Id"), "", "", "UserInfo.getOrganizationId().left(15)"},
		{"Profile", echo, "vals", ref("$Profile.Name"), "", "", "[SELECT Name FROM Profile WHERE Id = :UserInfo.getProfileId()].Name"},
		{"EmptyVariable", echo, "vals", ref("v"), variable(""), "", "null"},
		{"EmptyField", echo, "vals", ref("$Record.NoTxt__c"), "", "", "null"},
		{"EmptyFormula", echo, "vals", ref("f"), formula(`{!$Record.NoTxt__c}`), "", "null"},
	} {
		unreadActionFlow(files, c.kind, c.class, c.input, c.value, c.more)
		call := fmt.Sprintf("arrives('%s', %s);", c.kind, c.want)
		if c.unread != "" {
			call = fmt.Sprintf("insert rows('%s');", c.kind)
			want["t"+c.kind] = "Call of flow Un_" + c.kind + " fills " + c.input + " with " + c.unread
		}
		body += "    @IsTest static void t" + c.kind + "() { " + call + " }\n"
	}
	unreadActionFlow(files, "AutoSession", echo, "vals", ref("$Api.Session_ID"), "")
	// A fault connector takes the error as its text.
	unreadActionFlow(files, "Fault", echo+`<faultConnector><targetReference>Tell</targetReference></faultConnector>`, "vals", ref("$Api.Session_ID"), `<actionCalls><name>Tell</name><label>Tell</label>`+flowAt+echo+`<inputParameters><name>vals</name><value>`+ref("$Flow.FaultMessage")+`</value></inputParameters></actionCalls>`)
	// NATIVE flow_action_answers/org.tsv 5.Aq5_session_direct (both orgs).
	want["tOld"] = "Call of flow Un_Session fills vals with $Api.Session_ID"
	const rows = `    static List<FiTrig__c> rows(String kind) { return new List<FiTrig__c>{ new FiTrig__c(Name = 'a', Kind__c = kind), new FiTrig__c(Name = 'b', Kind__c = kind) }; }
`
	saveRepairSource(files, "classes/UnreadTest.cls", "ApexClass", "@IsTest private class UnreadTest {\n"+rows+body+`
    static void arrives(String kind, String want) { insert rows(kind); System.assertEquals(new List<String>{ want, want }, ActEcho.got); }
    @IsTest static void tFault() { insert rows('Fault'); System.assertEquals(2, ActEcho.got.size()); for (String one : ActEcho.got) System.assert(one.contains('fills vals with $Api.Session_ID, which Glade cannot read'), one); }
    @IsTest static void tStarted() { Flow.Interview.createInterview('Un_AutoSession', new Map<String, Object>()).start(); System.assertEquals(new List<String>{'********'}, ActEcho.got); }
}`)
	// Apex saved before API 50 gets the error too.
	saveRepairSource(files, "classes/UnreadOldTest.cls", "ApexClass", "@IsTest private class UnreadOldTest {\n"+rows+"    @IsTest static void tOld() { insert rows('Session'); }\n}")
	files[summaryRoot+"classes/UnreadOldTest.cls-meta.xml"] = `<ApexClass` + summaryNS + `<apiVersion>49.0</apiVersion><status>Active</status></ApexClass>`
	inBothTiers(t, func(t *testing.T) {
		seen := 0
		for _, suite := range Run(newConformanceProjectCache(t).index(t, "62.0", files), Options{NoDiskCache: true}).Suites {
			for _, row := range suite.Cases {
				seen++
				got := ""
				if row.Problem != nil {
					got = row.Problem.Message
				}
				if text := want[row.MethodName]; (text == "") != (got == "") || !strings.Contains(got, text) {
					t.Errorf("%s: got %q, want %q", row.MethodName, got, text)
				}
			}
		}
		if seen != 16 {
			t.Errorf("%d of 16 cases", seen)
		}
	})
}

// Each result of an Invocable.Action has the output at the place of its invocation, one
// refused invocation in between has none, and the writes of the first of two calls are
// taken back. The number of calls is captured (flow_action_inputs FcInvoke c60 to c66),
// the outputs and the writes are not.
func TestInvocableActionGivesEachInvocationItsOutput(t *testing.T) {
	files := map[string]string{"config/project-scratch-def.json": `{"edition":"Developer"}`}
	saveRepairSource(files, "classes/ActPair.cls", "ApexClass", `public class ActPair {
    public static List<Integer> sizes = new List<Integer>();
    public class Req { @InvocableVariable public String text; @InvocableVariable public Id key; }
    public class Out { @InvocableVariable public String text; }
    @InvocableMethod public static List<Out> run(List<Req> vals) {
        sizes.add(vals.size()); List<Out> out = new List<Out>(); List<Account> made = new List<Account>();
        for (Req one : vals) { Out o = new Out(); o.text = one.text + '!'; out.add(o); made.add(new Account(Name = one.text)); }
        insert made; vals.clear();
        return out;
    }
}`)
	saveRepairSource(files, "classes/ActText.cls", "ApexClass", `public class ActText { @InvocableMethod public static List<String> run(List<String> vals) { if (vals.contains('boom')) throw new IllegalArgumentException('no'); List<String> out = new List<String>(); for (String one : vals) out.add(one + '!'); return out; } }`)
	saveRepairSource(files, "classes/PairTest.cls", "ApexClass", `@IsTest private class PairTest {
    static List<Invocable.Action.Result> run(String name, String input, List<String> texts, String badKey) {
        Invocable.Action a = Invocable.Action.createCustomAction('apex', name);
        for (Integer i = 0; i < texts.size(); i++) { if (i > 0) a.addInvocation(); a.setInvocationParameter(input, texts[i]); if (texts[i] == badKey) a.setInvocationParameter('key', 'nope'); }
        return a.invoke();
    }
    @IsTest static void objects() {
        List<Invocable.Action.Result> r = run('ActPair', 'text', new List<String>{ 'a', 'b', 'c' }, null);
        for (Integer i = 0; i < 3; i++) System.assertEquals('abc'.substring(i, i + 1) + '!', r[i].getOutputParameters().get('text'));
        System.assertEquals(new List<Integer>{ 3 }, ActPair.sizes);
    }
    @IsTest static void refusedBetween() {
        List<Invocable.Action.Result> r = run('ActPair', 'text', new List<String>{ 'a', 'b', 'c' }, 'b');
        System.assertEquals('a!', r[0].getOutputParameters().get('text'));
        System.assertEquals('c!', r[2].getOutputParameters().get('text'));
        System.assertEquals(false, r[1].isSuccess());
        System.assertEquals('INVALID_INPUT', r[1].getErrors()[0].getCode());
        System.assertEquals(new List<Integer>{ 2, 2 }, ActPair.sizes);
        System.assertEquals(2, [SELECT COUNT() FROM Account]);
    }
    @IsTest static void texts() {
        List<Invocable.Action.Result> r = run('ActText', 'vals', new List<String>{ 'a', 'b' }, null);
        System.assertEquals('a!', r[0].getOutputParameters().get('output'));
        System.assertEquals('b!', r[1].getOutputParameters().get('output'));
    }
    @IsTest static void thrown() {
        for (Invocable.Action.Result r : run('ActText', 'vals', new List<String>{ 'a', 'boom' }, null)) {
            System.assertEquals(false, r.isSuccess());
            System.assertEquals('APEX_FAILED', r.getErrors()[0].getCode());
            System.assertEquals('An Apex error occurred: System.IllegalArgumentException: no', r.getErrors()[0].getMessage());
        }
    }
}`)
	checkSummaryCases(t, files, 4)
}
