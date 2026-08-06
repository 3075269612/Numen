package attachment

import (
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
)

// Error is a structured attachment validation error.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Code + ": " + e.Message
}

// LoadPath loads one image attachment from a sandbox-relative path.
func LoadPath(baseDir, rel string, policy sandbox.Policy) (corectx.AttachmentInput, error) {
	if strings.TrimSpace(rel) == "" {
		return corectx.AttachmentInput{}, &Error{Code: "INVALID_ATTACHMENT", Message: "attachment path is required"}
	}
	target, err := sandbox.Resolve(baseDir, rel)
	if err != nil {
		return corectx.AttachmentInput{}, &Error{Code: "SANDBOX_ESCAPE", Message: err.Error()}
	}
	info, err := os.Stat(target)
	if err != nil {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_READ_FAILED", Message: err.Error()}
	}
	if info.IsDir() {
		return corectx.AttachmentInput{}, &Error{Code: "INVALID_ATTACHMENT", Message: "attachment path is a directory"}
	}
	mime := MimeFromPath(target)
	if !policy.AllowsAttachmentMime(mime) {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_FORMAT_DENIED", Message: "attachment mime not allowed"}
	}
	if err := policy.CheckAttachmentSize(info.Size()); err != nil {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_SIZE_LIMIT", Message: err.Error()}
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_READ_FAILED", Message: err.Error()}
	}
	if len(data) == 0 {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_EMPTY", Message: "attachment is empty"}
	}
	return corectx.AttachmentInput{
		ID:        "att_" + run.NewTraceID(),
		Kind:      "image",
		Ref:       rel,
		MimeType:  mime,
		SizeBytes: int64(len(data)),
		Data:      data,
	}, nil
}

// FromMultipart loads one image attachment from a multipart part into memory.
func FromMultipart(part *multipart.Part, policy sandbox.Policy, index int) (corectx.AttachmentInput, error) {
	if part == nil {
		return corectx.AttachmentInput{}, &Error{Code: "INVALID_ATTACHMENT", Message: "attachment part is required"}
	}
	mime := MimeFromHeader(part.Header.Get("Content-Type"))
	if mime == "" || mime == "application/octet-stream" {
		mime = MimeFromPath(part.FileName())
	}
	if !policy.AllowsAttachmentMime(mime) {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_FORMAT_DENIED", Message: "attachment mime not allowed"}
	}
	data, err := io.ReadAll(io.LimitReader(part, policy.MaxAttachmentBytes+1))
	if err != nil {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_READ_FAILED", Message: err.Error()}
	}
	if int64(len(data)) > policy.MaxAttachmentBytes {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_SIZE_LIMIT", Message: "attachment exceeds max size"}
	}
	if len(data) == 0 {
		return corectx.AttachmentInput{}, &Error{Code: "ATTACHMENT_EMPTY", Message: "attachment is empty"}
	}
	return corectx.AttachmentInput{
		ID:        fmt.Sprintf("att_%s_%d", run.NewTraceID(), index),
		Kind:      "image",
		Ref:       part.FileName(),
		MimeType:  mime,
		SizeBytes: int64(len(data)),
		Data:      data,
	}, nil
}

// Validate checks an already-loaded attachment against policy.
func Validate(in corectx.AttachmentInput, policy sandbox.Policy) error {
	if strings.TrimSpace(in.ID) == "" {
		return &Error{Code: "INVALID_ATTACHMENT", Message: "attachment id is required"}
	}
	if in.Kind != "image" {
		return &Error{Code: "ATTACHMENT_FORMAT_DENIED", Message: "attachment kind must be image"}
	}
	if !policy.AllowsAttachmentMime(in.MimeType) {
		return &Error{Code: "ATTACHMENT_FORMAT_DENIED", Message: "attachment mime not allowed"}
	}
	if err := policy.CheckAttachmentSize(in.SizeBytes); err != nil {
		return &Error{Code: "ATTACHMENT_SIZE_LIMIT", Message: err.Error()}
	}
	if len(in.Data) == 0 {
		return &Error{Code: "ATTACHMENT_EMPTY", Message: "attachment is empty"}
	}
	return nil
}

// MimeFromPath infers an image MIME from a file name.
func MimeFromPath(p string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(p), ".")) {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "webp":
		return "image/webp"
	case "gif":
		return "image/gif"
	default:
		return "application/octet-stream"
	}
}

// MimeFromHeader normalizes a Content-Type header value.
func MimeFromHeader(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if i := strings.IndexByte(v, ';'); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return v
}
