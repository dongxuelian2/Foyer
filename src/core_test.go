package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestChineseSub(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"夏天.mkv", "夏天.srt", "夏天.chs.ass", "夏天.eng.srt", "夏天.S01E01.srt", "夏天2.chs.srt", "夏天 2.srt", "夏天.exe"} {
		os.WriteFile(filepath.Join(dir, name), nil, 0600)
	}
	a, e := scan(dir)
	if e != nil || len(a) != 1 {
		t.Fatal(e, a)
	}
	s := sidecars(a[0].Src)
	if len(s) != 3 || filepath.Base(bestSub(s, "zh")) != "夏天.chs.ass" || filepath.Base(bestSub(s, "en")) != "夏天.eng.srt" || bestSub(s, "off") != "" {
		t.Fatal(s)
	}
}
func TestCommand(t *testing.T) {
	c := Config{Profile: "电视", Night: "夜间模式", UHD: "高画质", New: true}
	a := args(c, "D:/Movies/春天 2160p.mkv", "D:/春 天.srt", "00:07:32", 23)
	if !reflect.DeepEqual(a, []string{"D:/Movies/春天 2160p.mkv", "/sub=D:/春 天.srt", "/new", "/seek=00:07:32", "config=夜间模式"}) {
		t.Fatal(a)
	}
	if args(c, "a.2160p.mp4", "", "invalid", 12)[2] != "config=高画质" {
		t.Fatal("wrong preset")
	}
}
func TestReject(t *testing.T) {
	for _, src := range []string{"http://a.com/x.mp4", "https://a.com/x.exe", "https://a.com/x", "file:///d:/foo.mkv", "/add"} {
		if _, err := sanitize(Film{Src: src}); err == nil {
			t.Fatal(src)
		}
	}
	if _, err := sanitize(Film{Src: "https://a.com/one.MP4?v=2"}); err != nil {
		t.Fatal(err)
	}
}

type mock func(r *http.Request) (*http.Response, error)

func (m mock) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func fixture(t *testing.T) {
	dataDir = t.TempDir()
	db = Library{Config: Config{Folder: dataDir, Quality: "balanced", Lang: "zh"}}
	metaCache = map[string]Detail{}
	old := netClient
	t.Cleanup(func() { netClient = old })
	netClient = &http.Client{Transport: mock(func(r *http.Request) (*http.Response, error) {
		s := ""
		switch r.URL.Path {
		case "/advancedsearch.php":
			s = `{"response":{"docs":[{"identifier":"film","title":"Demo","year":1926}]}}`
		case "/metadata/film":
			s = `{"files":[{"name":"sample.mp4"},{"name":"film.mkv","size":"6500","height":"2160"},{"name":"film.mp4","size":"4500","height":"720"},{"name":"电影.chs.srt"},{"name":"small.webm","size":"100"},{"name":"private.mp4","private":"true"}],"reviews":[{"reviewer":"Me","reviewtitle":"<i>Nice</i>","reviewbody":"A &amp; B"}]}`
		case "/download/film/film.mp4":
			s = "\x00\x00\x00\x18ftypisom"
		case "/download/film/电影.chs.srt":
			s = "1\n00:00:00,000 --> 00:00:01,000\n字幕"
		case "/bad.mp4":
			s = "<html>error</html>"
		case "/short.mp4":
			s = "short"
		default:
			return nil, errors.New("unexpected url")
		}
		n := len(s)
		if s == "short" {
			n++
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(s)), ContentLength: int64(n), Header: make(http.Header)}, nil
	})}
}
func TestSearchMetadataDownload(t *testing.T) {
	fixture(t)
	a, e := search("demo")
	if e != nil || len(a) != 1 || a[0].Year != "1926" {
		t.Fatal(e, a)
	}
	f := a[0]
	put(f)
	for q, v := range map[string]string{"balanced": "film.mp4", "best": "film.mkv", "small": "small.webm"} {
		d, e := details(f.ID, q)
		if e != nil || len(d.Versions) != 3 || d.Versions[0].Name != v || d.Reviews[0].Text != "A & B" {
			t.Fatal(e, d)
		}
	}
	j := &Job{}
	e = download(context.Background(), j, f, db.Config)
	if e != nil {
		t.Fatal(e)
	}
	out := get(f.Src).Local
	if !regular(out) || len(sidecars(out)) != 1 || j.Done != j.Total {
		t.Fatal(out, *j)
	}
	if download(context.Background(), j, f, db.Config) == nil {
		t.Fatal("overwritten")
	}
}
func TestFailedDownload(t *testing.T) {
	fixture(t)
	for _, n := range []string{"bad", "short"} {
		if download(context.Background(), &Job{}, Film{Src: "https://example.org/" + n + ".mp4"}, db.Config) == nil {
			t.Fatal(n)
		}
	}
	files, _ := os.ReadDir(dataDir)
	if len(files) != 0 {
		t.Fatal(files)
	}
}
func TestLoopback(t *testing.T) {
	h := handler("127.0.0.1:8090", "session")
	for _, key := range []string{"session", "bad", ""} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8090/api", strings.NewReader(`{"Op":"ping"}`))
		r.Header.Set("Origin", "http://127.0.0.1:8090")
		r.Header.Set("X-Foyer", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (w.Code == 200) != (key == "session") {
			t.Fatal(w.Code)
		}
	}
}
