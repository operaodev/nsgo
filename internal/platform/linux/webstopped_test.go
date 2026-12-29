//go:build linux && !android

package linux

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// TestWebStoppedLoadReportsThePageShown follows a link to a file and stops a page that does not answer: both start a load that no error ends, so OnNavigationStateChange has to say that the page before is still the one shown.
func TestWebStoppedLoadReportsThePageShown(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	if os.Getenv("NSGO_TEST_WEBKIT_PROCESS") != t.Name() {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = isolatedWebEnv(t, t.TempDir(), "NSGO_TEST_WEBKIT_PROCESS="+t.Name())
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if strings.Contains(string(out), "--- SKIP") {
			t.Skipf("%s", out)
		}
		return
	}
	if err := openWebKit(); err != nil {
		t.Skip(err)
	}
	asked, answer := make(chan struct{}, 1), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file":
			rw.Header().Set("Content-Type", "application/octet-stream")
			rw.Header().Set("Content-Disposition", `attachment; filename="file.bin"`)
			fmt.Fprint(rw, "file")
		case "/slow":
			asked <- struct{}{}
			<-answer
		default:
			rw.Header().Set("Content-Type", "text/html")
			fmt.Fprint(rw, "<!doctype html><title>Shown</title>")
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(answer) })
	title := "nsgo-native-" + t.Name()
	var root *core.Scope
	var ref core.Ref
	app := func(cx *core.Scope) core.Node {
		root = cx
		events := core.NewSignal(cx, "")
		// The title of a page can come in a state of its own, which says nothing new here.
		add := func(event string) {
			events.Update(func(v string) string {
				if strings.HasSuffix(v, ";"+event+";") {
					return v
				}
				return v + event + ";"
			})
		}
		cx.Effect(func() { cx.SetTitle(title + "|" + events.Get()) })
		dir := t.TempDir()
		return core.WebView{Source: core.WebSrc(server.URL + "/"), Ref: &ref,
			Style:           core.Style{Width: core.Pt(200), Height: core.Pt(120)},
			OnDownloadStart: func(_ core.WebDownloadRequest, decide func(string)) { decide(dir + "/file.bin") },
			OnNavigationStateChange: func(n core.WebNavigation) {
				add(fmt.Sprintf("%s %t", strings.TrimPrefix(n.URL, server.URL), n.Loading))
			},
			OnError: func(err error) { add("error " + err.Error()) },
		}
	}
	w := startTestWindow(t, app, Options{ID: title, Title: title, Width: 200, Height: 120})
	want := title + "|/ true;/ false;"
	waitForTitle(t, w, want)
	root.Post(func() { ref.InjectJavaScript("location.href = '/file'") })
	want += "/file true;/ false;"
	waitForTitle(t, w, want)
	root.Post(func() { ref.InjectJavaScript("location.href = '/slow'") })
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("the page that does not answer was never asked for")
	}
	want += "/slow true;"
	waitForTitle(t, w, want)
	root.Post(ref.StopLoading)
	want += "/ false;"
	waitForTitle(t, w, want)
}
