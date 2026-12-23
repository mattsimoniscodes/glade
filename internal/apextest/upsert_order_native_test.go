package apextest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var upsertOrderCase = regexp.MustCompile(`^(\S.* (?:part|all|statement|save)(?: ext)?)=`)

// Glade names the unique field and the record of a duplicate value where these
// rows have <unknown> for both.
var upsertOrderDuplicate = regexp.MustCompile(`\w+ duplicates value on record with id: (?:<id>|\w+)`)

// upsertOrderGaps are the cases with a difference. Only an all-or-none upsert
// of new and stored rows outside a trigger saves the new rows first. These
// save by the older path: a partial upsert ("part"), one inside a trigger, one
// of only new or only stored rows, and a plain insert or update. An
// all-or-none upsert ends at its first error, where Salesforce still runs the
// other rows before it takes everything back, so its log is shorter; the
// stored rows and the error row are the same.
var upsertOrderGaps = map[string][]string{
	"chunks": {"alternate300 part", "alternate450 part", "new210stored40 part", "stored40new210 part"},
	"chunksRefused": {"alternate300new1 all", "alternate300new1 part", "alternate300stored250 all", "alternate300stored250 part"},
	"failAll": {"s n:noa n all", "s n:nob n all", "s:noa s n all", "s:nob s n all"},
	"failBoth": {"n:noa s:noa part", "n:noa s:noa statement", "n:nob s:nob statement", "s:noa s n:noa n part", "s:noa s n:noa n statement", "s:nob n:noa part", "s:nob n:noa statement"},
	"failPart": {"s n:noa n part", "s n:nob n part", "s:noa s n part", "s:nob s n part"},
	"flowAfter": {"s:fa n:fa n:noa all", "s:fa n:fa n:noa part", "s:fa n:fa part"},
	"flowBefore": {"s:fb n:fb part"},
	"idsByKey": {"s n:noa all ext", "s n:noa part ext", "s n:nob all ext", "s s:nob all ext", "s s:nob part ext", "s:noa n part ext", "s:nob n part ext"},
	"nestedChunkPart": {"alternate201n > key 201 part ext"},
	"nestedKey": {"n:upa s > delete 1 all", "n:upa s > delete 1 part", "n:upa s > delete 1 part ext", "n:upa s > new key 1 part", "n:upa s > new key 1 part ext", "s n:upb n > key 2 all", "s n:upb n > key 2 part", "s n:upb n > key 2 part ext"},
	"nestedTotal": {"n:upa > n n:noa part", "n:upa > s n n:noa part", "n:upa > s n part", "n:upa > s:noa n part", "s n:upa > n n:noa part", "s n:upa > s n n:noa part", "s n:upa > s:noa n part"},
	"noKey": {"201 n without key s199 n part ext", "n without key s n all ext", "n without key s n part ext"},
	"orderPart": {"n n s s part", "n s n s part", "s n part", "s s n n part"},
	"queryThrown": {"n:qboom all", "n:qboom part", "s n:qboom all", "s n:qboom n all", "s n:qboom n part", "s n:qboom part", "s:qboom n all", "s:qboom n part"},
	"savepointAll": {"n:sp all", "s n:sp all", "s n:spx all"},
	"savepointPart": {"n:sp part", "s n:sp part", "s n:spn part", "s n:spx part", "s:sp n part"},
	"swapChunks": {"200 swap 0 200 all", "200 swap 0 200 part"},
	"swapSmall": {"n s swap 0 1 all", "n s swap 0 1 all ext", "s n swap 1 0 all", "s n swap 1 0 all ext", "s n swap 1 0 part", "s s n swap 0 1 part", "s s swap 0 1 part"},
	"thrown": {"s n:boom n all", "s n:boom n part", "s:boom n all", "s:boom n part"},
	"ways": {"s n s part ext"},
	"workflow": {"s:wf n:wf n:noa all", "s:wf n:wf n:noa part", "s:wf n:wf part"},
	"workflowOld": {"s:noa n:wf s:wf all", "s:noa n:wf s:wf part", "s:noa s:wf all", "s:noa s:wf n all", "s:noa s:wf n part", "s:noa s:wf part"},
	"workflowOne": {"n:wf n part", "n:wf n save", "n:wf n statement", "n:wf part", "n:wf save", "n:wf statement", "s:wf part", "s:wf s:wf part", "s:wf s:wf statement", "s:wf statement"},
}

// upsertOrderGapsBefore67 are the cases that differ before 67.0 only.
var upsertOrderGapsBefore67 = map[string][]string{
	"workflowOne": {"s:wf s:wf save", "s:wf save"},
}

// upsertOrderCases maps each case of an outcome to its text.
func upsertOrderCases(outcome string) map[string]string {
	cases, name := map[string]string{}, ""
	for _, line := range strings.Split(outcome, "\n") {
		if match := upsertOrderCase.FindStringSubmatch(line); match != nil {
			name = match[1]
			line = line[len(match[0]):]
		} else {
			line = "\n" + line
		}
		cases[name] += line
	}
	return cases
}

// TestUpsertOrderMatchesNative upserts lists of new and stored rows and logs
// every trigger run, the roll-up of their parent and the marks of a flow.
//
// NATIVE upsert_order/org.tsv, @IsTest at 50.0, 62.0, 67.0 and 68.0.
func TestUpsertOrderMatchesNative(t *testing.T) {
	const dir = "testdata/conformance/upsert_order"
	data, err := os.ReadFile(dir + "/org.tsv")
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
			native[api][row[2]] = strings.ReplaceAll(row[3], `\n`, "\n")
		}
	}
	cache := newConformanceProjectCache(t)
	for _, api := range []string{"50.0", "62.0", "67.0", "68.0"} {
		t.Run(api, func(t *testing.T) {
			files := map[string]string{"config/project-scratch-def.json": `{"edition":"Developer"}`}
			err := filepath.WalkDir(dir+"/force-app", func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				source, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				name, err := filepath.Rel(dir, path)
				text := string(source)
				if strings.HasSuffix(path, ".cls-meta.xml") || strings.HasSuffix(path, ".trigger-meta.xml") {
					text = strings.ReplaceAll(text, "50.0", api)
				}
				// A lone new row rolls back its caller's savepoint here, which ends the
				// method before the mixed upserts.
				text = strings.Replace(text, "'n:sp', 's n:sp'", "'s n:sp'", 1)
				files[filepath.ToSlash(name)] = text
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			seen := 0
			for _, suite := range Run(cache.index(t, api, files), Options{NoDiskCache: true, Parallelism: 4}).Suites {
				for _, result := range suite.Cases {
					want, ok := native[api][result.MethodName]
					if !ok {
						continue
					}
					seen++
					if result.Problem == nil {
						t.Errorf("%s passed", result.MethodName)
						continue
					}
					message := upsertOrderDuplicate.ReplaceAllString(result.Problem.Message, "<unknown> duplicates value on record with id: <unknown>")
					got := upsertOrderCases(strings.TrimPrefix(message, "Assertion Failed: "))
					for name, text := range upsertOrderCases(want) {
						if slices.Contains(upsertOrderGaps[result.MethodName], name) ||
							api < "67.0" && slices.Contains(upsertOrderGapsBefore67[result.MethodName], name) {
							if got[name] == text {
								t.Errorf("%s: %s matches now, remove it from the gaps", result.MethodName, name)
							}
							continue
						}
						if got[name] != text {
							t.Errorf("%s: %s\ngot  %s\nwant %s", result.MethodName, name, got[name], text)
						}
					}
				}
			}
			if seen != len(native[api]) {
				t.Errorf("compared %d methods, native has %d", seen, len(native[api]))
			}
		})
	}
}
