package desktop

import (
	"encoding/base64"
	"mime"
	"os"
	"path/filepath"
	"strings"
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
	for _, existing := range a.attachments {
		if existing.Path != "" {
			known[existing.Path] = true
		}
	}

	added := 0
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
			// A folder is never expanded: walking an arbitrary tree would hand
			// the Runtime credentials and dotfiles the person never chose.
			a.showToast(Tf("不支持拖入文件夹：%s", filepath.Base(abs)))
			continue
		}
		if !info.Mode().IsRegular() {
			// Sockets, devices, and other special files are not Runtime input.
			a.status = "无法读取附件：" + filepath.Base(abs)
			continue
		}
		if known[abs] {
			continue
		}
		entry, ok := a.buildAttachmentFile(abs, root, filepath.Base(abs), &embedded)
		if !ok {
			continue
		}
		a.attachments = append(a.attachments, entry)
		known[abs] = true
		added++
	}
	if added > 0 {
		// A collision can appear later than the first drop, so every attachment
		// name is re-derived from the complete set. Adding b/foo.jpg renames the
		// earlier foo.jpg to a/foo.jpg instead of leaving one ambiguous name.
		a.reconcileAttachmentNames()
		a.showToast(Tf("已添加 %d 个附件", added))
		a.loadAttachmentPreviews()
	}
}

func (a *nativeApp) loadAttachmentPreviews() {
	for _, attachment := range a.attachments {
		if attachment.Preview != nil || attachment.Path == "" ||
			!strings.HasPrefix(strings.ToLower(attachment.MimeType), "image/") {
			continue
		}
		path := attachment.Path
		go func() {
			data, err := readBoundedFile(path, nativeMaxImageBytes)
			if err != nil {
				return
			}
			image, err := decodeBoundedImage(data)
			if err != nil {
				return
			}
			a.dispatch(func() {
				for i := range a.attachments {
					if a.attachments[i].Path == path && a.attachments[i].Preview == nil {
						a.attachments[i].Preview = image
					}
				}
			})
		}()
	}
}

// reconcileAttachmentNames derives each attachment's display name from the
// complete attachment set. Files that share a base name keep the shortest
// distinguishing path suffix, including attachments added by an earlier drop,
// so the prompt never contains two indistinguishable file names.
func (a *nativeApp) reconcileAttachmentNames() {
	groups := make(map[string][]string, len(a.attachments))
	for _, f := range a.attachments {
		if f.Path == "" {
			continue
		}
		base := filepath.Base(f.Path)
		groups[base] = append(groups[base], f.Path)
	}
	for i := range a.attachments {
		f := &a.attachments[i]
		if f.Path == "" {
			continue
		}
		base := filepath.Base(f.Path)
		if group := groups[base]; len(group) > 1 {
			f.Name = distinguishingPathName(f.Path, group)
			continue
		}
		f.Name = base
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
		data, readErr := readBoundedFile(abs, nativeMaxEmbeddedAttachment)
		if readErr != nil {
			a.status = "无法读取附件：" + name
			return attachment{}, false
		}
		// Credit the budget with the bytes actually read: a file that grew
		// between Stat and the read would otherwise under-count the base64
		// payload and let session/prompt exceed the ACP request limit.
		embeddedBytes := int64(len(data))
		if *embedded+embeddedBytes > nativeMaxEmbeddedAttachment {
			a.status = "内嵌附件总大小超出上限，未附加：" + name
			return attachment{}, false
		}
		entry.Size = embeddedBytes
		entry.Data = base64.StdEncoding.EncodeToString(data)
		entry.Embedded = true
		*embedded += embeddedBytes
	}
	return entry, true
}
