package desktop

import (
	"encoding/base64"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// nativeMaxFolderAttachmentFiles bounds how many files one dropped folder may
// contribute to a single composer. A folder can stand for an arbitrarily large
// tree, and every file becomes its own Runtime attachment, so intake stays
// bounded; the person can still drop specific files when a folder is larger.
const nativeMaxFolderAttachmentFiles = 64

// nativeFolderSkipDirs never contribute documents to a dropped folder. Walking
// them would exhaust the file budget before reaching the folder's content (a
// project drop would attach .git objects instead of its sources).
var nativeFolderSkipDirs = map[string]bool{
	".git":         true,
	".hg":          true,
	".svn":         true,
	"node_modules": true,
	".venv":        true,
	"__pycache__":  true,
}

// addAttachmentPaths appends external file paths to the composer and is the one
// intake used by the file dialog, a drop on the composer, and a drop elsewhere
// in the window. It must run on the UI thread. A dropped folder becomes one
// folder attachment whose regular files are expanded only when the prompt is
// sent, because the Runtime input contract carries files, not directories.
func (a *nativeApp) addAttachmentPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	root := a.workspace
	if root == "" {
		root = a.draftCwd
	}
	embedded := embeddedAttachmentBytes(a.attachments)
	known := make(map[string]bool, len(a.attachments))
	for _, existing := range a.attachments {
		if existing.Path != "" {
			known[existing.Path] = true
		}
		for _, child := range existing.Children {
			if child.Path != "" {
				known[child.Path] = true
			}
		}
	}
	added := 0
	truncatedFolder := false
	remainingFolderFiles := nativeMaxFolderAttachmentFiles
	for _, raw := range paths {
		abs, err := filepath.Abs(raw)
		if err != nil {
			abs = raw
		}
		info, err := os.Stat(abs)
		if err != nil {
			a.status = "无法读取附件：" + filepath.Base(abs)
			continue
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			// Sockets, devices, and other special files are not Runtime input.
			a.status = "无法读取附件：" + filepath.Base(abs)
			continue
		}
		if !info.IsDir() {
			if known[abs] {
				continue
			}
			entry, ok := a.buildAttachmentFile(abs, root, &embedded)
			if !ok {
				continue
			}
			a.attachments = append(a.attachments, entry)
			known[abs] = true
			added++
			continue
		}
		if known[abs] {
			continue
		}
		if remainingFolderFiles <= 0 {
			// The folder budget is spent; do not pretend the folder is empty.
			truncatedFolder = true
			continue
		}
		files, folderTruncated := expandDroppedFolder(abs, remainingFolderFiles)
		if folderTruncated {
			// The files already collected are the most useful prefix, and a
			// later folder cannot expand past the same budget.
			truncatedFolder = true
			remainingFolderFiles = 0
		} else {
			remainingFolderFiles -= len(files)
		}
		if len(files) == 0 {
			a.status = "文件夹中没有可附加的文件：" + filepath.Base(abs)
			continue
		}
		folder := attachment{Name: filepath.Base(abs), Path: abs, Folder: true}
		for _, file := range files {
			if known[file] {
				continue
			}
			child, ok := a.buildAttachmentFile(file, root, &embedded)
			if !ok {
				continue
			}
			folder.Children = append(folder.Children, child)
			folder.Size += child.Size
			known[file] = true
		}
		if len(folder.Children) == 0 {
			a.status = "文件夹中没有可附加的文件：" + filepath.Base(abs)
			continue
		}
		a.attachments = append(a.attachments, folder)
		known[abs] = true
		added++
	}
	if added > 0 {
		a.showToast(Tf("已添加 %d 个附件", added))
	}
	if truncatedFolder {
		a.showToast(Tf("文件夹内文件较多，仅添加前 %d 个", nativeMaxFolderAttachmentFiles))
	}
}

// buildAttachmentFile applies the prompt budget and workspace policy to one
// regular file. Files inside the session workspace travel as resource links;
// files outside it are embedded (bounded), so the Runtime can materialize them
// even though they are not reachable from the session directory.
func (a *nativeApp) buildAttachmentFile(abs, root string, embedded *int64) (attachment, bool) {
	entry := attachment{Name: filepath.Base(abs), Path: abs, MimeType: mime.TypeByExtension(filepath.Ext(abs))}
	if strings.HasPrefix(strings.ToLower(entry.MimeType), "image/") {
		if info, statErr := os.Stat(abs); statErr == nil && info.Size() <= nativeMaxEmbeddedAttachment {
			if data, readErr := os.ReadFile(abs); readErr == nil {
				if image, decodeErr := ui.DecodeImage(data); decodeErr == nil {
					entry.Preview = image
				}
			}
		}
	}
	info, statErr := os.Stat(abs)
	if statErr != nil {
		a.status = "无法读取附件：" + entry.Name
		return attachment{}, false
	}
	entry.Size = info.Size()
	if !pathWithinDirectory(root, abs) {
		if info.Size() > nativeMaxEmbeddedAttachment {
			a.status = "附件过大，未附加：" + entry.Name
			return attachment{}, false
		}
		if *embedded+info.Size() > nativeMaxEmbeddedAttachment {
			a.status = "内嵌附件总大小超出上限，未附加：" + entry.Name
			return attachment{}, false
		}
		data, readErr := os.ReadFile(abs)
		if readErr != nil {
			a.status = "无法读取附件：" + entry.Name
			return attachment{}, false
		}
		entry.Data = base64.StdEncoding.EncodeToString(data)
		entry.Embedded = true
		*embedded += info.Size()
	}
	return entry, true
}

// expandDroppedFolder collects up to limit regular files below root, in
// WalkDir's lexical order so a drop is deterministic. Symlinks and special
// files are skipped rather than followed, which avoids cycles and paths that
// escape the dropped folder. truncated reports that more files exist than the
// budget returned.
func expandDroppedFolder(root string, limit int) (files []string, truncated bool) {
	if limit <= 0 {
		return nil, true
	}
	walkRoot := root
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		walkRoot = resolved
	}
	_ = filepath.WalkDir(walkRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// An unreadable entry is skipped; it must not fail the whole drop.
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if path != walkRoot && nativeFolderSkipDirs[entry.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		files = append(files, path)
		if len(files) > limit {
			truncated = true
			return fs.SkipAll
		}
		return nil
	})
	if len(files) > limit {
		files = files[:limit]
	}
	return files, truncated
}
