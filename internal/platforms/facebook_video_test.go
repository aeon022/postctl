package platforms

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aeon022/postctl/internal/models"
)

// A video must go to /videos (the photo endpoint answers "Can't Read Files").
func TestFacebookPostsVideoToVideoEndpoint(t *testing.T) {
	var path, body string
	srv, _ := mastoServer(t, func(r mReq, n int, w http.ResponseWriter) {})
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(b)
		_, _ = w.Write([]byte(`{"id":"vid7"}`))
	})
	f := newFB(t, srv.URL, true)
	local := filepath.Join(t.TempDir(), "clip.MOV")
	if err := os.WriteFile(local, []byte("MOVIEDATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	for src, want := range map[string]string{
		"https://example.com/v/clip.mp4": "file_url=https%3A%2F%2Fexample.com%2Fv%2Fclip.mp4",
		local:                            "MOVIEDATA",
	} {
		id, err := f.Post(context.Background(), &models.Post{Body: "Hallo", Images: []string{src}})
		if err != nil || id != "vid7" || path != "/page42/videos" {
			t.Fatalf("%s: id=%q path=%q err=%v", src, id, path, err)
		}
		if !strings.Contains(body, want) || !strings.Contains(body, "Hallo") || !strings.Contains(body, "description") {
			t.Errorf("%s: body %q", src, body)
		}
	}
	path = ""
	if _, err := f.Post(context.Background(), &models.Post{Images: []string{"https://example.com/a.jpg", "https://example.com/b.mp4"}}); err == nil || path != "" {
		t.Errorf("a video among several media must fail before anything is uploaded: path=%q err=%v", path, err)
	}
}
