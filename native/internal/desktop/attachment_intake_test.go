package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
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

// A dropped folder is a UI gesture, not a Runtime attachment: the Runtime
// input contract carries files, so the folder expands into the regular files
// it contains and skips metadata/dependency trees that are never documents.
func TestDroppedFolderExpandsIntoFiles(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace

	folder := t.TempDir()
	writeAttachmentTestFile(t, folder, "notes.txt", "hello")
	writeAttachmentTestFile(t, folder, "docs/readme.md", "# hi")
	writeAttachmentTestFile(t, folder, ".git/config", "ignored")
	writeAttachmentTestFile(t, folder, "node_modules/pkg/index.js", "ignored")
	writeAttachmentTestFile(t, folder, "src/__pycache__/cache.pyc", "ignored")

	a.addAttachmentPaths([]string{folder})

	if len(a.attachments) != 1 {
		t.Fatalf("attachments = %d, want one folder chip: %+v", len(a.attachments), a.attachments)
	}
	folderAttachment := a.attachments[0]
	if !folderAttachment.Folder || folderAttachment.Name != filepath.Base(folder) {
		t.Fatalf("folder attachment = %+v, want the dropped folder", folderAttachment)
	}
	if len(folderAttachment.Children) != 2 {
		t.Fatalf("folder children = %d, want 2: %+v", len(folderAttachment.Children), folderAttachment.Children)
	}
	got := []string{folderAttachment.Children[0].Name, folderAttachment.Children[1].Name}
	if strings.Join(got, ",") != "notes.txt,readme.md" && strings.Join(got, ",") != "readme.md,notes.txt" {
		t.Fatalf("folder child names = %v, want the two documents", got)
	}
	for _, att := range folderAttachment.Children {
		if !att.Embedded || att.Data == "" {
			t.Fatalf("outside-workspace file %q must be embedded: %+v", att.Name, att)
		}
	}
}

// A folder drop stays bounded. The person can still drop specific files, so
// the cap is a prefix budget rather than an unbounded attachment list.
func TestDroppedFolderExpansionIsBounded(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace

	folder := t.TempDir()
	for i := 0; i < nativeMaxFolderAttachmentFiles+5; i++ {
		writeAttachmentTestFile(t, folder, filepath.Join("files", fmt.Sprintf("f%03d.txt", i)), "x")
	}

	a.addAttachmentPaths([]string{folder})

	if len(a.attachments) != 1 || len(a.attachments[0].Children) != nativeMaxFolderAttachmentFiles {
		t.Fatalf("attachments = %+v, want one folder chip with the %d-file cap", a.attachments, nativeMaxFolderAttachmentFiles)
	}
	wantToast := Tf("文件夹内文件较多，仅添加前 %d 个", nativeMaxFolderAttachmentFiles)
	found := false
	for _, toast := range a.toasts {
		if toast.Text == wantToast {
			found = true
		}
	}
	if !found {
		t.Fatalf("toasts = %+v, want the truncation notice %q", a.toasts, wantToast)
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

// A folder chip is flattened back into its files only when the prompt is
// sent, so the Runtime receives files while the composer shows one attachment.
func TestFolderAttachmentFlattensIntoFileBlocks(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace
	folder := t.TempDir()
	writeAttachmentTestFile(t, folder, "one.txt", "1")
	writeAttachmentTestFile(t, folder, "two.md", "# 2")
	a.addAttachmentPaths([]string{folder})

	blocks := attachmentContentBlocks(a.attachments)
	if len(blocks) != 2 {
		t.Fatalf("blocks = %+v, want the folder's two files", blocks)
	}
	for _, block := range blocks {
		if block.Type != "resource" || block.Name == "" || block.Data == "" {
			t.Fatalf("block = %+v, want an embedded file resource", block)
		}
	}
}

// The composer projects a dropped folder as one chip; its files stay nested
// instead of flooding the attachment row.
func TestDroppedFolderRendersAsOneChip(t *testing.T) {
	SetLocale("zh")
	t.Cleanup(func() { SetLocale("zh") })
	a := testApp()
	a.workspace = t.TempDir()
	a.draftCwd = a.workspace
	folder := t.TempDir()
	writeAttachmentTestFile(t, folder, "inside-one.txt", "1")
	writeAttachmentTestFile(t, folder, "inside-two.txt", "2")

	tt := ui.NewTester(a.view, 1180, 760)
	rect, ok := tt.Find("+")
	if !ok {
		t.Fatal("composer attachment button not rendered")
	}
	if taken := tt.DropFiles(rect.X+rect.W/2, rect.Y+rect.H/2, folder); !taken {
		t.Fatal("the composer did not take the dropped folder")
	}
	name := filepath.Base(folder)
	if !tt.HasText(name) {
		t.Fatalf("the composer did not render the folder chip %q", name)
	}
	if !tt.HasText(Tf("%d 个文件", 2)) {
		t.Fatal("the folder chip does not show its file count")
	}
	if tt.HasText("inside-one.txt") || tt.HasText("inside-two.txt") {
		t.Fatal("the folder's files must stay nested in one chip")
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
	file := writeAttachmentTestFile(t, t.TempDir(), "dropped.txt", "hello")

	tt := ui.NewTester(a.view, 1180, 760)
	// The attachment button sits inside the composer box, so its box is a
	// reliable point inside the drop target.
	rect, ok := tt.Find("+")
	if !ok {
		t.Fatal("composer attachment button not rendered")
	}
	if taken := tt.DropFiles(rect.X+rect.W/2, rect.Y+rect.H/2, file); !taken {
		t.Fatal("the composer did not take the dropped file")
	}
	if len(a.attachments) != 1 || a.attachments[0].Name != "dropped.txt" {
		t.Fatalf("attachments = %+v, want the dropped file", a.attachments)
	}
	if !tt.HasText("dropped.txt") {
		t.Fatal("the composer did not render the dropped attachment chip")
	}
}
