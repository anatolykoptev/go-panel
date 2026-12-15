package resource

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"

	"github.com/anatolykoptev/go-panel/csrf"
)

// UploadPolicy opts an action into multipart/form-data. The handler owns
// file validation and storage. Close opened files before the handler returns.
type UploadPolicy struct {
	// MaxBytes caps the whole encoded body, including fields and boundaries.
	// Must be positive.
	MaxBytes int64
	// MaxMemoryBytes is the file data budget passed to ParseMultipartForm.
	// Zero spills nonempty files to disk. Negative values are invalid.
	MaxMemoryBytes int64
	// Fields lists allowed file input names. At least one name is required.
	// Ordinary text fields are unrestricted. The app decides which files
	// are required and whether it accepts multiple files per field.
	Fields []string
}

func (u *UploadPolicy) validatedCopy() *UploadPolicy {
	if u == nil {
		return nil
	}
	if u.MaxBytes <= 0 || u.MaxMemoryBytes < 0 {
		panic("resource: MountAction requires positive Upload.MaxBytes and nonnegative Upload.MaxMemoryBytes")
	}
	if len(u.Fields) == 0 {
		panic("resource: MountAction requires at least one Upload.Fields entry")
	}
	for _, name := range u.Fields {
		if strings.TrimSpace(name) == "" {
			panic("resource: MountAction requires nonblank upload field names")
		}
	}
	policy := *u
	policy.Fields = slices.Clone(u.Fields)
	return &policy
}

func (u *UploadPolicy) parse(w http.ResponseWriter, r *http.Request) error {
	// A cached form would bypass both limits.
	if r.MultipartForm != nil {
		return errors.New("multipart form already parsed")
	}
	r.Body = http.MaxBytesReader(w, r.Body, u.MaxBytes)
	if err := r.ParseMultipartForm(u.MaxMemoryBytes); err != nil {
		return err
	}
	// The parser stops at the closing boundary. Count the epilogue too.
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return err
	}
	for name := range r.MultipartForm.File {
		if !slices.Contains(u.Fields, name) {
			return errors.New("unexpected upload field")
		}
	}
	// FormValue prefers query parameters to multipart fields. Only the
	// submitted body may supply the token to the shared verifier.
	r.Form[csrf.FormField] = r.MultipartForm.Value[csrf.FormField]
	return nil
}

func writeUploadError(w http.ResponseWriter, err error) {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) || errors.Is(err, multipart.ErrMessageTooLarge) {
		http.Error(w, "upload too large", http.StatusRequestEntityTooLarge)
		return
	}
	http.Error(w, "bad request", http.StatusBadRequest)
}

func cleanupUpload(ctx context.Context, form *multipart.Form) {
	if err := form.RemoveAll(); err != nil {
		slog.WarnContext(ctx, "resource: removing temporary upload files failed", "err", err)
	}
}
