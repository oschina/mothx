package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeAttachmentTestFile(t *testing.T, root, rel, content string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A directory is never expanded into its contents: walking an arbitrary tree
// would hand the Runtime credentials and dotfiles the person never chose.
func TestDroppedFolderIsRejected(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace

	folder := t.TempDir()
	writeAttachmentTestFile(t, folder, "notes.txt", "hello")
	writeAttachmentTestFile(t, folder, ".env", "SECRET=1")
	writeAttachmentTestFile(t, folder, ".ssh/id_rsa", "PRIVATE")

	a.addAttachmentPaths([]string{folder})

	if len(a.attachments) != 0 {
		t.Fatalf("attachments = %+v, want a dropped folder to add nothing", a.attachments)
	}
	wantToast := Tf("不支持拖入文件夹：%s", filepath.Base(folder))
	found := false
	for _, toast := range a.toasts {
		if toast.Text == wantToast {
			found = true
		}
	}
	if !found {
		t.Fatalf("toasts = %+v, want the folder rejection notice %q", a.toasts, wantToast)
	}
}

// Two files with the same base name must keep the path information that tells
// them apart, for the prompt and for the composer chip.
func TestDroppedSameNamedFilesKeepPathSuffixes(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	workspace := t.TempDir()
	a := testApp()
	a.workspace = workspace
	a.draftCwd = workspace

	first := writeAttachmentTestFile(t, workspace, "a/foo.jpg", "one")
	second := writeAttachmentTestFile(t, workspace, "b/foo.jpg", "two")

	a.addAttachmentPaths([]string{first, second})

	if len(a.attachments) != 2 {
		t.Fatalf("attachments = %d, want both files: %+v", len(a.attachments), a.attachments)
	}
	got := []string{a.attachments[0].Name, a.attachments[1].Name}
	if strings.Join(got, ",") != "a/foo.jpg,b/foo.jpg" {
		t.Fatalf("attachment names = %v, want path-qualified names", got)
	}
	if a.attachments[0].Path != first || a.attachments[1].Path != second {
		t.Fatalf("attachment paths = %q, %q; want the dropped paths", a.attachments[0].Path, a.attachments[1].Path)
	}

	blocks := attachmentContentBlocks(a.attachments)
	if len(blocks) != 2 {
		t.Fatalf("blocks = %+v, want both files", blocks)
	}
	if blocks[0].Name != "a/foo.jpg" || blocks[1].Name != "b/foo.jpg" {
		t.Fatalf("block names = %q, %q; want path-qualified names", blocks[0].Name, blocks[1].Name)
	}
}

// A collision that appears in a later drop renames the earlier attachment too,
// so the composer never keeps an ambiguous bare name beside a qualified one.
func TestSameNamedDropRenamesEarlierAttachment(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	workspace := t.TempDir()
	a := testApp()
	a.workspace = workspace
	a.draftCwd = workspace
	first := writeAttachmentTestFile(t, workspace, "a/foo.jpg", "one")
	second := writeAttachmentTestFile(t, workspace, "b/foo.jpg", "two")

	a.addAttachmentPaths([]string{first})
	if len(a.attachments) != 1 || a.attachments[0].Name != "foo.jpg" {
		t.Fatalf("first drop = %+v, want the bare name", a.attachments)
	}

	a.addAttachmentPaths([]string{second})
	if len(a.attachments) != 2 {
		t.Fatalf("attachments = %d, want both drops", len(a.attachments))
	}
	got := []string{a.attachments[0].Name, a.attachments[1].Name}
	if strings.Join(got, ",") != "a/foo.jpg,b/foo.jpg" {
		t.Fatalf("attachment names = %v, want both names path-qualified", got)
	}

	a.removeAttachment(1)
	if len(a.attachments) != 1 || a.attachments[0].Name != "foo.jpg" {
		t.Fatalf("after removing the collision = %+v, want the bare name restored", a.attachments)
	}
}

// A unique file name stays a bare name: path qualification is only a
// disambiguation for collisions.
func TestDroppedUniqueFileNameStaysBare(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	workspace := t.TempDir()
	a := testApp()
	a.workspace = workspace
	a.draftCwd = workspace
	file := writeAttachmentTestFile(t, workspace, "docs/notes.txt", "hello")

	a.addAttachmentPaths([]string{file})

	if len(a.attachments) != 1 || a.attachments[0].Name != "notes.txt" {
		t.Fatalf("attachments = %+v, want the bare file name", a.attachments)
	}
}

func TestDroppedFilesAreNotAttachedTwice(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace
	file := writeAttachmentTestFile(t, t.TempDir(), "notes.txt", "hello")

	a.addAttachmentPaths([]string{file})
	a.addAttachmentPaths([]string{file})

	if len(a.attachments) != 1 {
		t.Fatalf("attachments = %d, want the duplicate drop to add nothing: %+v", len(a.attachments), a.attachments)
	}
}

// Files inside the session workspace travel as resource links; only files
// outside it are embedded, and both keep the size shown on the chip.
func TestDroppedWorkspaceFilesStayLinked(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	workspace := t.TempDir()
	a := testApp()
	a.workspace = workspace
	a.draftCwd = workspace
	file := writeAttachmentTestFile(t, workspace, "docs/notes.txt", "hello")
	a.addAttachmentPaths([]string{file})

	if len(a.attachments) != 1 {
		t.Fatalf("attachments = %d, want 1", len(a.attachments))
	}
	att := a.attachments[0]
	if att.Embedded || att.Data != "" || att.Size != int64(len("hello")) {
		t.Fatalf("workspace attachment = %+v, want a sized resource link", att)
	}
}

// Attachments are flattened into file content blocks when the prompt is sent.
func TestFileAttachmentsFlattenIntoFileBlocks(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace
	outside := t.TempDir()
	writeAttachmentTestFile(t, outside, "one.txt", "1")
	writeAttachmentTestFile(t, outside, "two.md", "# 2")
	a.addAttachmentPaths([]string{
		filepath.Join(outside, "one.txt"),
		filepath.Join(outside, "two.md"),
	})

	blocks := attachmentContentBlocks(a.attachments)
	if len(blocks) != 2 {
		t.Fatalf("blocks = %+v, want the two files", blocks)
	}
	for _, block := range blocks {
		if block.Type != "resource" || block.Name == "" || block.Data == "" {
			t.Fatalf("block = %+v, want an embedded file resource", block)
		}
	}
}

// The composer takes a drop itself, so the window-level listener never sees it
// twice. This proves the view wiring, not just the intake function.
func TestComposerTakesDroppedFiles(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace
	a.draft = "keep this draft"
	file := writeAttachmentTestFile(t, t.TempDir(), "dropped.txt", "hello")

	tt := newTestWindow(t, a.view, 1180, 760)
	// The attachment button sits inside the composer box, so its box is a
	// reliable point inside the drop target.
	rect, ok := tt.Find("+")
	if !ok {
		t.Fatal("composer attachment button not rendered")
	}
	hint := T("松开以添加附件")
	if tt.HasExactText(hint) || !tt.DragFiles(rect.Center()) || !tt.HasExactText(hint) {
		t.Fatal("dragging a file over the composer should reveal the drop hint")
	}
	tt.DragFilesOut()
	if tt.HasExactText(hint) || len(a.attachments) != 0 || a.draft != "keep this draft" {
		t.Fatal("leaving the composer should clear the hint and preserve the draft")
	}
	tt.DragFiles(rect.Center())
	drop, ok := tt.Find(hint)
	if !ok || !tt.DropFiles(drop.Center(), file) {
		t.Fatal("the composer did not take the dropped file")
	}
	if tt.HasExactText(hint) || a.draft != "keep this draft" {
		t.Fatal("dropping a file should clear the hint and preserve the draft")
	}
	if len(a.attachments) != 1 || a.attachments[0].Name != "dropped.txt" {
		t.Fatalf("attachments = %+v, want the dropped file", a.attachments)
	}
	if !tt.HasText("dropped.txt") {
		t.Fatal("the composer did not render the dropped attachment chip")
	}
}

func TestComposerShowsFullNameOnlyForClippedAttachments(t *testing.T) {
	a := testApp()
	long := strings.Repeat("project-", 8) + "report.md"
	a.attachments = []attachment{{Name: "notes.txt"}, {Name: long}}
	tt := newTestWindow(t, a.view, 1180, 760)
	for _, tc := range []struct {
		name string
		want int // label, plus a tooltip when clipped
	}{{"notes.txt", 1}, {long, 2}} {
		if err := tt.Hover(tc.name); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if got := countText(tt.Texts(), tc.name); got != tc.want {
			t.Fatalf("hovering %q showed the name %d times, want %d", tc.name, got, tc.want)
		}
	}
}
