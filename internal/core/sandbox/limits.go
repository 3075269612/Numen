package sandbox

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (p Policy) CheckReadSize(size int64) error {
	if size > p.MaxReadBytes {
		return fmt.Errorf("file exceeds max read size %d bytes", p.MaxReadBytes)
	}
	return nil
}

func (p Policy) CheckWriteSize(size int64) error {
	if size > p.MaxWriteBytes {
		return fmt.Errorf("content exceeds max write size %d bytes", p.MaxWriteBytes)
	}
	return nil
}

func (p Policy) CheckAttachmentSize(size int64) error {
	if size > p.MaxAttachmentBytes {
		return fmt.Errorf("attachment exceeds max size %d bytes", p.MaxAttachmentBytes)
	}
	return nil
}

func (p Policy) AllowsEncoding(name string) bool {
	for _, e := range p.AllowedEncodings {
		if strings.EqualFold(e, name) {
			return true
		}
	}
	return false
}

func (p Policy) AllowsFormat(path string) bool {
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	ext = strings.ToLower(ext)
	if ext == "" {
		ext = "txt"
	}
	for _, f := range p.AllowedWriteFormats {
		if strings.EqualFold(f, ext) {
			return true
		}
	}
	return false
}

func (p Policy) AllowsDocumentFormat(path string) bool {
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	ext = strings.ToLower(ext)
	if ext == "" {
		ext = "txt"
	}
	for _, f := range p.AllowedDocumentFormats {
		if strings.EqualFold(f, ext) {
			return true
		}
	}
	return false
}

func (p Policy) AllowsAttachmentMime(mime string) bool {
	mime = strings.ToLower(strings.TrimSpace(mime))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	for _, m := range p.AllowedAttachmentMimes {
		if strings.EqualFold(m, mime) {
			return true
		}
	}
	return false
}
