package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestAutomaticSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		checks := 0
		go Schedule(ctx, func() { checks++ })
		synctest.Wait()
		for _, step := range []struct {
			after time.Duration
			want  int
		}{{29 * time.Second, 0}, {time.Second, 1}, {23 * time.Hour, 1}, {time.Hour, 2}} {
			time.Sleep(step.after)
			synctest.Wait()
			if checks != step.want {
				t.Fatalf("expected %d checks, got %d", step.want, checks)
			}
		}
		cancel()
		time.Sleep(24 * time.Hour)
		synctest.Wait()
		if checks != 2 {
			t.Fatal("update check after quit")
		}
	})
}

func localFeed(t *testing.T, version string, setup []byte, change string) (Source, *atomic.Int32) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Sign(version, bytes.NewReader(setup), key)
	if err != nil {
		t.Fatal(err)
	}
	switch change {
	case "signature":
		data = bytes.Replace(data, []byte(version), []byte("99.0.1"), 1)
	case "payload":
		setup = []byte("modified setup")
	case "unsigned":
		data = []byte("{}")
	}
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/windows-x64.json":
			if change == "unavailable" {
				w.WriteHeader(503)
				return
			}
			if change == "redirect" {
				http.Redirect(w, r, "http://localhost/manifest", 302)
				return
			}
			w.Write(data)
		case "/" + Filename(version):
			requests.Add(1)
			w.Write(setup)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return Source{Feed: server.URL, PublicKey: base64.StdEncoding.EncodeToString(pub), Current: "0.9.2", Dir: t.TempDir(), client: server.Client()}, &requests
}

func TestStageUpdate(t *testing.T) {
	src, downloads := localFeed(t, "0.10.0", []byte("test setup"), "")
	p, err := src.Check(t.Context())
	if err != nil || p == nil || p.Version != "0.10.0" || downloads.Load() != 1 {
		t.Fatal(p, err)
	}
	for _, tray := range []bool{false, true} {
		command, err := p.command(tray)
		if err != nil || command.Path != filepath.Join(src.Dir, stagedName) ||
			!slices.Contains(command.Args, "/DIR="+src.Dir) ||
			slices.Contains(command.Args, "/RESUMETRAY=1") != tray {
			t.Fatal(command, err)
		}
	}
	if err := os.WriteFile(p.path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if cmd, err := p.command(false); cmd != nil || err == nil {
		t.Fatal("changed setup accepted")
	}
}

func TestRejectUntrustedUpdates(t *testing.T) {
	for _, change := range []string{"signature", "payload", "unsigned", "unavailable", "redirect", "wrong-key", "http", "cancelled", "missing-feed"} {
		t.Run(change, func(t *testing.T) {
			src, downloads := localFeed(t, "1.0.0", []byte("test setup"), change)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch change {
			case "wrong-key":
				src.PublicKey = base64.StdEncoding.EncodeToString(make([]byte, 32))
			case "http":
				src.Feed = "http://localhost/"
			case "cancelled":
				cancel()
			case "missing-feed":
				src.Feed = ""
			}
			if p, err := src.Check(ctx); err == nil || p != nil {
				t.Fatal(p, err)
			}
			if change != "payload" && downloads.Load() > 0 {
				t.Fatal("untrusted manifest triggered download")
			}
			if entries, err := os.ReadDir(src.Dir); err != nil || len(entries) != 0 {
				t.Fatal("left a partial update", entries, err)
			}
		})
	}
}

func TestOnlyNewerStableVersions(t *testing.T) {
	for _, version := range []string{"0.9.2", "0.9.1", "0.8.10"} {
		src, downloads := localFeed(t, version, []byte("old"), "")
		if p, err := src.Check(t.Context()); err != nil || p != nil || downloads.Load() != 0 {
			t.Fatal(version, p, err)
		}
	}
	for _, version := range []string{"0.1", "0.1.1-rc.1", "1.2.03", "v3.1.1", "0.1.65536", "1.1.1/../app"} {
		if _, err := parseVersion(version); err == nil {
			t.Fatal("invalid version", version)
		}
	}
}
