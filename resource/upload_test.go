package resource_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/anatolykoptev/go-panel/csrf"
	"github.com/anatolykoptev/go-panel/resource"
)

func uploadRequest(t *testing.T, cookie, token, field string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	if token != "" {
		if err := m.WriteField(csrf.FormField, token); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.WriteField("note", "import"); err != nil {
		t.Fatal(err)
	}
	part, err := m.CreateFormFile(field, "example.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, "a,b\n"); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/admin/import", &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookie})
	return r
}

// Falsification: revert the upload branch and valid requests get 403.
// Drop MaxBytesReader or the final drain and an oversized body reaches the
// handler. Skip field or CSRF checks and the corresponding rejection fails.
// Remove deferred cleanup and the isolated temp directory retains a file.
func TestMountAction_Upload(t *testing.T) {
	for _, tc := range []struct {
		name string
		want int
	}{
		{"exact limit", 204},
		{"in memory", 204},
		{"over limit", 413},
		{"oversized epilogue", 413},
		{"missing csrf", 403},
		{"query csrf", 403},
		{"wrong session", 403},
		{"bad query", 400},
		{"unexpected file", 400},
		{"malformed", 400},
		{"already parsed", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			t.Setenv("TMP", dir)
			p := newWriterPanel()
			cookie, _ := loginAndGetCookie(t, p)
			token := csrf.Issue(testCSRFKey, cookie, csrf.DefaultTTL)
			bodyToken, field := token, "data"
			switch tc.name {
			case "missing csrf", "query csrf":
				bodyToken = ""
			case "wrong session":
				bodyToken = csrf.Issue(testCSRFKey, "another-session", csrf.DefaultTTL)
			case "unexpected file":
				field = "other"
			}
			r := uploadRequest(t, cookie, bodyToken, field)
			policy := &resource.UploadPolicy{MaxBytes: r.ContentLength, Fields: []string{"data"}}
			switch tc.name {
			case "in memory":
				policy.MaxMemoryBytes = 4
			case "over limit":
				policy.MaxBytes /= 2
			case "oversized epilogue":
				r.Body = io.NopCloser(io.MultiReader(r.Body, bytes.NewReader([]byte("extra"))))
			case "query csrf":
				r.URL.RawQuery = url.Values{csrf.FormField: {token}}.Encode()
			case "bad query":
				r.URL.RawQuery = "bad=%xx"
			case "malformed":
				r.Header.Set("Content-Type", "multipart/form-data")
			case "already parsed":
				if err := r.ParseMultipartForm(1024); err != nil {
					t.Fatal(err)
				}
			}
			r.ContentLength = -1
			ran := false
			p.MountAction(resource.ActionSpec{Path: "import", Upload: policy, Handler: func(w http.ResponseWriter, r *http.Request) {
				ran = true
				checkUploadedFile(t, r, tc.name != "in memory")
				w.WriteHeader(http.StatusNoContent)
			}})
			policy.Fields[0] = "other"
			policy.MaxBytes = 1
			w := httptest.NewRecorder()
			p.Handler().ServeHTTP(w, r)
			if w.Code != tc.want || ran != (tc.want == 204) {
				t.Errorf("status %d, ran %v, want %d", w.Code, ran, tc.want)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatalf("upload cleanup: %v, %v", files, err)
			}
		})
	}
}

func checkUploadedFile(t *testing.T, r *http.Request, wantDisk bool) {
	t.Helper()
	if r.MultipartForm == nil || r.PostForm.Get("note") != "import" {
		t.Fatal("handler did not receive parsed form")
	}
	f, _, err := r.FormFile("data")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, disk := f.(*os.File); disk != wantDisk {
		t.Errorf("unexpected disk backing: %v", disk)
	}
	if b, err := io.ReadAll(f); err != nil || string(b) != "a,b\n" {
		t.Fatalf("file contents %q, err %v", b, err)
	}
}

// Falsification: skip validation at mount and invalid policies register.
func TestMountAction_InvalidUploadPolicy(t *testing.T) {
	for _, policy := range []resource.UploadPolicy{
		{Fields: []string{"data"}},
		{MaxBytes: 1, MaxMemoryBytes: -1, Fields: []string{"data"}},
		{MaxBytes: 1},
		{MaxBytes: 1, Fields: []string{"data", " "}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("mounted invalid policy %+v", policy)
				}
			}()
			newWriterPanel().MountAction(resource.ActionSpec{Path: "import", Upload: &policy, Handler: http.NotFound})
		}()
	}
}
