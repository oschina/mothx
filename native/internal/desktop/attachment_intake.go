package desktop

import (
	"encoding/base64"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// addAttachmentPaths appends external file paths to the composer and is the one
// intake used by the file dialog, a drop on the composer, and a drop elsewhere
// in the window. It must run on the UI thread.
//
// Folders are deliberately not expanded here. Walking an arbitrary directory
// would hand the Runtime files the person never chose (credentials, dotfiles,
// secrets), so Native accepts only the regular files that were actually
// dropped or picked.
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
	usedNames := make(map[string]bool, len(a.attachments))
	existingByBase := make(map[string][]string)
	for _, existing := range a.attachments {
		if existing.Path != "" {
			known[existing.Path] = true
			base := filepath.Base(existing.Path)
			existingByBase[base] = append(existingByBase[base], existing.Path)
		}
		if existing.Name != "" {
			usedNames[existing.Name] = true
		}
	}

	// Resolve and validate the dropped entries first, so duplicate base names
	// in one gesture can be detected before any name is chosen.
	files := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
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
		if info.IsDir() {
			a.status = "不支持拖入文件夹：" + filepath.Base(abs)
			continue
		}
		if !info.Mode().IsRegular() {
			// Sockets, devices, and other special files are not Runtime input.
			a.status = "无法读取附件：" + filepath.Base(abs)
			continue
		}
		if known[abs] || seen[abs] {
			continue
		}
		seen[abs] = true
		files = append(files, abs)
	}
	if len(files) == 0 {
		return
	}

	// Group every path that shares a base name. When two files are both called
	// foo.jpg, the attachment name becomes the shortest path suffix that keeps
	// them distinct (for example a/foo.jpg and b/foo.jpg), so the Runtime and
	// the transcript keep the path information the bare file name loses.
	byBase := make(map[string][]string, len(files))
	for base, existing := range existingByBase {
		byBase[base] = append(byBase[base], existing...)
	}
	for _, abs := range files {
		base := filepath.Base(abs)
		byBase[base] = append(byBase[base], abs)
	}

	added := 0
	for _, abs := range files {
		base := filepath.Base(abs)
		name := base
		if group := byBase[base]; len(group) > 1 {
			name = distinguishingPathName(abs, group)
		}
		if usedNames[name] {
			name = filepath.ToSlash(abs)
		}
		entry, ok := a.buildAttachmentFile(abs, root, name, &embedded)
		if !ok {
			continue
		}
		a.attachments = append(a.attachments, entry)
		known[abs] = true
		usedNames[name] = true
		added++
	}
	if added > 0 {
		a.showToast(Tf("已添加 %d 个附件", added))
	}
}

// distinguishingPathName returns the shortest slash-separated path suffix of
// abs that is unique among group. It never returns a bare component that is
// also carried by another path in the group, so same-named files stay
// distinguishable in the prompt and in the composer chip.
func distinguishingPathName(abs string, group []string) string {
	abs = filepath.Clean(abs)
	parts := strings.Split(filepath.ToSlash(abs), "/")
	for depth := 1; depth <= len(parts); depth++ {
		suffix := strings.Join(parts[len(parts)-depth:], "/")
		unique := true
		for _, other := range group {
			other = filepath.Clean(other)
			if other == abs {
				continue
			}
			otherParts := strings.Split(filepath.ToSlash(other), "/")
			if len(otherParts) < depth {
				continue
			}
			if strings.Join(otherParts[len(otherParts)-depth:], "/") == suffix {
				unique = false
				break
			}
		}
		if unique {
			return suffix
		}
	}
	return filepath.ToSlash(abs)
}

// buildAttachmentFile applies the prompt budget and workspace policy to one
// regular file. Files inside the session workspace travel as resource links;
// files outside it are embedded (bounded), so the Runtime can materialize them
// even though they are not reachable from the session directory. name is the
// display/attachment name, which may include a path suffix to keep same-named
// files distinct.
func (a *nativeApp) buildAttachmentFile(abs, root, name string, embedded *int64) (attachment, bool) {
	entry := attachment{Name: name, Path: abs, MimeType: mime.TypeByExtension(filepath.Ext(abs))}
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
		a.status = "无法读取附件：" + name
		return attachment{}, false
	}
	entry.Size = info.Size()
	if !pathWithinDirectory(root, abs) {
		if info.Size() > nativeMaxEmbeddedAttachment {
			a.status = "附件过大，未附加：" + name
			return attachment{}, false
		}
		if *embedded+info.Size() > nativeMaxEmbeddedAttachment {
			a.status = "内嵌附件总大小超出上限，未附加：" + name
			return attachment{}, false
		}
		data, readErr := os.ReadFile(abs)
		if readErr != nil {
			a.status = "无法读取附件：" + name
			return attachment{}, false
		}
		entry.Data = base64.StdEncoding.EncodeToString(data)
		entry.Embedded = true
		*embedded += info.Size()
	}
	return entry, true
}
