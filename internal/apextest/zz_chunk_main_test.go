// Added by chunkrun.sh in a temporary commit that is never pushed to a branch.
package apextest

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// TestMain hands the run to zz_chunk.py when go test started this binary (go
// test always passes -test.paniconexit0; a test that re-runs os.Args[0] does
// not). Every other start goes to the package's own TestMain.
func TestMain(m *testing.M) {
	flag.Parse()
	if flag.Lookup("test.paniconexit0").Value.String() != "true" || flag.Lookup("test.list").Value.String() != "" {
		chunkOrigTestMain(m)
		return
	}
	python, err := exec.LookPath("python3")
	if err == nil {
		var self string
		if self, err = os.Executable(); err == nil {
			err = syscall.Exec(python, append([]string{"python3", "-I", "zz_chunk.py", self}, os.Args[1:]...), os.Environ())
		}
	}
	fmt.Fprintf(os.Stderr, "chunk: %v\n", err)
	os.Exit(2)
}
