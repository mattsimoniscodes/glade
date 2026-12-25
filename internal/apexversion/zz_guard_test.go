package apexversion

import (
	"os"
	"os/exec"
	"testing"
)

func zzRun(t *testing.T, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@x", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@x")
	out, err := cmd.CombinedOutput()
	if len(out) > 6000 {
		out = out[len(out)-6000:]
	}
	t.Logf("ZZ %s %v: %v\n%s", name, args, err, out)
	if err != nil {
		t.Fail()
	}
}

func TestZZGuard(t *testing.T) {
	zzRun(t, "git", "init", "-q", ".")
	zzRun(t, "git", "add", "-A")
	zzRun(t, "git", "rm", "-q", "--cached", "internal/apexversion/zz_guard_test.go")
	zzRun(t, "git", "commit", "-q", "-m", "x")
	zzRun(t, "go", "test", "./internal/repoguard")
	zzRun(t, "go", "vet", "-trimpath", "./...")
}
