package apextest

import (
	"path/filepath"
	"testing"
)

// The example reads a label of a package, which it declares in glade.yml.
func TestResourcesLabelsExampleDeclaresItsPackage(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "local-tests", "resources-labels")
	for _, suite := range Run(loadTestIndex(t, root), Options{NoDiskCache: true}).Suites {
		for _, c := range suite.Cases {
			if c.Problem != nil {
				t.Errorf("%s.%s: %s", c.ClassName, c.Name, c.Problem.Message)
			}
		}
	}
}
