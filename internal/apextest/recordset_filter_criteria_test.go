package apextest

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// filterCriteriaKnownGap names the captured lines Glade does not model: the
// checked IsActive of criteria below API 52, picklist sizes and values, and
// what bundle configs, policies and aggregation policies refuse.
func filterCriteriaKnownGap(method, name string) bool {
	switch method {
	case "picks", "policies":
		return true
	case "rfc":
		return name == "stored IsActive"
	case "children":
		return name == "ApptBundleConfig"
	case "toConfig", "toPolicy", "toAggr":
		return !strings.HasPrefix(name, "crit")
	}
	return false
}

// filterCriteriaFields keeps the field names of a described object. Types and
// flags of the captured describe are not compared.
func filterCriteriaFields(value string) string {
	var names []string
	for _, field := range strings.Split(value, ",") {
		name, _, _ := strings.Cut(field, ":")
		if name != "CurrencyIsoCode" { // needs multiple currencies natively
			names = append(names, name)
		}
	}
	return strings.Join(names, ",")
}

// TestRecordsetFilterCriteriaMatchesNative describes filter criteria and the
// objects that use them, and inserts each with and without criteria.
//
// NATIVE recordset_filter_criteria/org.tsv, @IsTest at 50.0-68.0.
func TestRecordsetFilterCriteriaMatchesNative(t *testing.T) {
	const dir = "testdata/conformance/recordset_filter_criteria/"
	data, err := os.ReadFile(dir + "org.tsv")
	if err != nil {
		t.Fatal(err)
	}
	native := map[string]map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n")[1:] {
		row := strings.SplitN(line, "\t", 4)
		for _, api := range strings.Fields(row[0]) {
			if native[api] == nil {
				native[api] = map[string]string{}
			}
			native[api][row[1]+"."+row[2]] = strings.ReplaceAll(row[3], `\n`, "\n")
		}
	}
	projects := newConformanceProjectCache(t)
	for _, api := range conformanceAPIVersions() {
		t.Run(api, func(t *testing.T) {
			files := map[string]string{
				"config/project-scratch-def.json": `{"edition":"Developer"}`,
			}
			const path = "force-app/main/default/classes/L2Rf.cls"
			files[path] = readSavedApexFixture(t, dir+"L2Rf.cls")
			files[path+"-meta.xml"] = gapClassMeta(api)
			var seen []string
			for _, suite := range Run(projects.index(t, api, files), Options{NoDiskCache: true, Parallelism: 4}).Suites {
				for _, result := range suite.Cases {
					method := suite.Name + "." + result.MethodName
					want, ok := native[api][method]
					if !ok {
						continue
					}
					seen = append(seen, method)
					if result.Problem == nil {
						t.Errorf("%s passed", method)
						continue
					}
					got := strings.TrimPrefix(result.Problem.Message, "Assertion Failed: ")
					if !strings.Contains(want, "=") {
						if got != want {
							t.Errorf("%s = %q, want %q", method, got, want)
						}
						continue
					}
					facts := map[string]string{}
					for _, line := range strings.Split(got, "\n") {
						name, value, _ := strings.Cut(line, "=")
						facts[name] = value
					}
					for _, line := range strings.Split(want, "\n") {
						name, value, _ := strings.Cut(line, "=")
						if filterCriteriaKnownGap(result.MethodName, name) {
							continue
						}
						seenValue := facts[name]
						if strings.Contains(value, ":") && strings.Contains(value, ",") && !strings.Contains(value, "_") {
							value, seenValue = filterCriteriaFields(value), filterCriteriaFields(seenValue)
						}
						if seenValue != value {
							t.Errorf("%s %s\ngot  %s\nwant %s", method, name, seenValue, value)
						}
					}
				}
			}
			slices.Sort(seen)
			if len(slices.Compact(seen)) != len(native[api]) {
				t.Errorf("compared %v, native has %d methods", seen, len(native[api]))
			}
		})
	}
}
