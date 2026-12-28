package scripts

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func readTarGzMember(t *testing.T, archive, name string) []byte {
	t.Helper()
	file, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	for members := tar.NewReader(compressed); ; {
		header, err := members.Next()
		if errors.Is(err, io.EOF) {
			t.Fatalf("%s has no %s", archive, name)
		} else if err != nil {
			t.Fatal(err)
		}
		if header.Name == name {
			contents, err := io.ReadAll(members)
			if err != nil {
				t.Fatal(err)
			}
			return contents
		}
	}
}

// One repository variable decides whether a Windows failure stops a release.
func TestReleaseWindowsSwitch(t *testing.T) {
	document, source := readReleaseWorkflowDocument(t)
	if got := strings.Count(source, "vars.WINDOWS_BLOCKS_RELEASE"); got != 1 {
		t.Errorf("the Windows switch is read %d times, want once", got)
	}
	for name, job := range document.Jobs {
		for _, need := range workflowNeeds(job.Needs) {
			if strings.Contains(need, "windows") && name != "publish" && name != "attest-and-upload-windows" {
				t.Errorf("%s waits for %s", name, need)
			}
		}
	}
	publish := document.Jobs["publish"]
	match := releaseWorkflowStepIndex(t, publish, "Match the draft to the Windows result")
	if match > releaseWorkflowStepIndex(t, publish, "Download platform release assets") {
		t.Error("the draft must match the Windows result before its files are collected")
	}
	if want := "WINDOWS_FILES: ${{ needs.attest-and-upload-windows.result == 'success' }}"; !strings.Contains(source, want) {
		t.Errorf("release.yml missing %q", want)
	}
	if want := "needs.windows.result == 'success'"; !strings.Contains(document.Jobs["attest-and-upload-windows"].If, want) {
		t.Error("Windows files can be uploaded without a passed Windows run")
	}
}

func workflowNeeds(needs any) []string {
	switch value := needs.(type) {
	case string:
		return []string{value}
	case []any:
		var names []string
		for _, entry := range value {
			if name, ok := entry.(string); ok {
				names = append(names, name)
			}
		}
		return names
	}
	return nil
}

const windowsNotesFixture = `# Release Notes

## v1.2.3

- A change on every system.

<!-- windows-files -->
- Windows: this release has zip archives.
<!-- /windows-files -->

- Another change.

## v1.2.2

- Older.
`

func TestReleaseNotesKeepWindowsTextApart(t *testing.T) {
	notes := filepath.Join(t.TempDir(), "notes.md")
	write := func(text string) {
		if err := os.WriteFile(notes, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, error) {
		out, err := exec.Command("bash", append([]string{"release-notes.sh"}, args...)...).CombinedOutput()
		return string(out), err
	}
	write(windowsNotesFixture)
	common, err := run("v1.2.3", notes)
	if err != nil || strings.Contains(common, "indows") || !strings.Contains(common, "every system") || !strings.Contains(common, "Another change") {
		t.Fatalf("notes = %q, %v", common, err)
	}
	windows, err := run("--windows", "v1.2.3", notes)
	if err != nil || windows != "- Windows: this release has zip archives.\n" {
		t.Fatalf("Windows notes = %q, %v", windows, err)
	}
	if none, err := run("--windows", "v1.2.2", notes); err != nil || strings.TrimSpace(none) != "" {
		t.Fatalf("Windows notes of a release without them = %q, %v", none, err)
	}
	for _, line := range []string{"<!-- windows-files -->\n", "<!-- /windows-files -->\n"} {
		write(strings.Replace(windowsNotesFixture, line, "", 1))
		if out, err := run("v1.2.3", notes); err == nil || !strings.Contains(out, "unpaired windows-files line") {
			t.Fatalf("unpaired marker: %q, %v", out, err)
		}
	}
}

func TestReleaseWindowsDraft(t *testing.T) {
	const unix = "glade_v1.2.3_linux_amd64.tar.gz\nrelease-manifest-linux-amd64.json\n"
	const windows = "glade_v1.2.3_windows_amd64.zip\nglade_v1.2.3_windows_amd64.zip.sha256\nglade-dataweave_v1.2.3_windows_amd64.exe\nrelease-manifest-windows-amd64.json\n"
	const text = "- Windows: this release has zip archives."
	const mock = `#!/usr/bin/env bash
case "$*" in
  *"--json isDraft"*) echo "$DRAFT" ;;
  *"--json assets"*) cat "$STATE/assets" ;;
  *"--json body"*) cat "$STATE/body" ;;
  "release delete-asset v1.2.3 "*" --yes") grep -Fxv -- "$4" "$STATE/assets" > "$STATE/new"; mv "$STATE/new" "$STATE/assets"; echo delete >> "$STATE/calls" ;;
  "release edit v1.2.3 --notes-file "*) cp "$5" "$STATE/body"; echo notes >> "$STATE/calls" ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac
`
	for _, tc := range []struct {
		name, draft, passed, body   string
		wantAssets, wantBody, calls string
	}{
		{"failed", "true", "false", "Notes.\n", unix, "Notes.\n", "delete\ndelete\ndelete\ndelete\n"},
		{"passed", "true", "true", "Edited notes.\n", unix + windows, "Edited notes.\n\n" + text + "\n", "notes\n"},
		{"passed again", "true", "true", "Notes.\n\n" + text + "\n", unix + windows, "Notes.\n\n" + text + "\n", ""},
		{"published", "false", "false", "Notes.\n", unix + windows, "Notes.\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := t.TempDir()
			for name, content := range map[string]string{"assets": unix + windows, "body": tc.body, "calls": "", "gh": mock, "notes.md": windowsNotesFixture} {
				if err := os.WriteFile(filepath.Join(state, name), []byte(content), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", "release-windows-draft.sh", "v1.2.3", tc.passed)
			cmd.Env = append(os.Environ(), "GH_BIN="+filepath.Join(state, "gh"), "STATE="+state, "DRAFT="+tc.draft, "RELEASE_NOTES_FILE="+filepath.Join(state, "notes.md"))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("release-windows-draft.sh: %v\n%s", err, out)
			}
			for name, want := range map[string]string{"assets": tc.wantAssets, "body": tc.wantBody, "calls": tc.calls} {
				if got := string(mustReadFile(t, filepath.Join(state, name))); got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
		})
	}
}
