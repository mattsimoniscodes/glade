package apextest

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

const stockCountsFixture = "testdata/conformance/historical_lookup_debug/stock-counts/org.tsv"

// NATIVE stock-counts internal/apextest/testdata/conformance/historical_lookup_debug/stock-counts/org.tsv:2-41 saved 50,51,55,58,59,63,65-68
// NATIVE library-attributes internal/apextest/testdata/conformance/historical_lookup_debug/stock-library/org.tsv:2-58 saved 50-68
// NATIVE folder-attributes internal/apextest/testdata/conformance/historical_lookup_debug/stock-folder/org.tsv:2-20 saved 50-68
func TestSavedStockParents(t *testing.T) {
	data, err := os.ReadFile(stockCountsFixture)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string][]string{}
	apis := []string{}
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n")[1:] {
		cols := strings.Split(line, "\t")
		if len(cols) != 5 || cols[0] != "saved" || cols[3] != "visible count" {
			t.Fatalf("%s:%d: unexpected row %q", stockCountsFixture, i+2, line)
		}
		if _, ok := counts[cols[1]]; !ok {
			apis = append(apis, cols[1])
		}
		counts[cols[1]] = append(counts[cols[1]], fmt.Sprintf(
			"System.assertEquals(%s,Database.countQuery('select count() from %s'));", cols[4], cols[2]))
	}
	if len(apis) != 10 {
		t.Fatalf("captured APIs = %v", apis)
	}
	for _, api := range apis {
		t.Run(api, func(t *testing.T) {
			checkLookupBoundary(t, api, plainLookupOrg, "", strings.Join(counts[api], "\n")+`
    System.assertEquals(3,Database.countQuery('select count() from ContentWorkspacePermission'));
    System.assertEquals(1,Database.countQuery('select count() from ContentWorkspace'));
    System.assertEquals(1,Database.query('SELECT Id FROM Folder ORDER BY Id LIMIT 1').size());
    List<Folder> folders=[SELECT Type,Name,DeveloperName,AccessType,IsReadonly FROM Folder ORDER BY Id];
    System.assertEquals(5,folders.size());
    System.assertEquals('Shared App',folders[0].Name);
    System.assertEquals(0,[SELECT Id FROM CaseFeed].size());
    System.assertEquals(0,Database.query('SELECT Id FROM Calendar',AccessLevel.SYSTEM_MODE).size());
   `)
		})
	}
}

func TestSavedStockParentIsolation(t *testing.T) {
	checkLookupBoundary(t, "68.0", plainLookupOrg, "(SeeAllData=true)", `System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM CaseFeed'));`)
	checkLookupBoundary(t, "68.0", plainLookupOrg, "", `
  Case c = new Case(Subject='Local');
  insert c;
  insert new FeedItem(ParentId=c.Id,Body='Local');
  System.assertEquals(1, Database.countQuery('SELECT COUNT() FROM CaseFeed'));
 `)
}

// No native row covers these reads; each keeps the merge-base result. The
// captures show stock counts, Id selections and the folder and library
// attributes only.
func TestSavedStockParentsUncapturedReads(t *testing.T) {
	cases := []struct{ name, api, body string }{
		// The capture has no Calendar Name, Type or CaseFeed Type values.
		{"calendar name", "68.0", `System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM Calendar WHERE Name = null'));`},
		{"calendar type", "68.0", `System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM Calendar WHERE Type = \'User\''));`},
		{"casefeed type", "68.0", `System.assertEquals(0,Database.query('SELECT Type FROM CaseFeed ORDER BY Type').size());`},
		// The capture has no dynamic aggregate.
		{"listview aggregate", "68.0", `System.assertEquals(0,(Integer)Database.query('SELECT COUNT(Id) c FROM ListView')[0].get('c'));`},
		// Counts are captured at 59 and 63, not between them.
		{"appdefinition 61", "61.0", `System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM AppDefinition'));`},
		{"appdefinition 64", "64.0", `System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM AppDefinition'));`},
		// At 62 the capture saw only the first two rows by Id.
		{"appdefinition 62 count", "62.0", `System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM AppDefinition'));
    System.assertEquals(0,Database.query('SELECT Id FROM AppDefinition').size());
    System.assertEquals(2,Database.query('SELECT Id FROM AppDefinition ORDER BY Id LIMIT 2').size());`},
		// The capture has no scope, lock, view or all-rows clause.
		{"calendar for update", "68.0", `System.assertEquals(0,Database.query('SELECT Id FROM Calendar FOR UPDATE').size());`},
		{"appdefinition all rows", "68.0", `System.assertEquals(0,Database.query('SELECT Id FROM AppDefinition ALL ROWS').size());`},
		{"listview scope everything", "68.0", `System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM ListView USING SCOPE Everything'));`},
		{"listview for view", "68.0", `System.assertEquals(0,Database.query('SELECT Id FROM ListView FOR VIEW').size());`},
		{"calendar for reference", "68.0", `System.assertEquals(0,Database.query('SELECT Id FROM Calendar FOR REFERENCE').size());`},
		// The capture has no Case insert without a feed post.
		{"casefeed after case", "68.0", `insert new Case(Subject='Local');
    System.assertEquals(0,Database.countQuery('SELECT COUNT() FROM CaseFeed'));`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkLookupBoundary(t, tc.api, plainLookupOrg, "", tc.body)
		})
	}
}
