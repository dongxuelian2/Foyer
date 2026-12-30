package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Option struct {
	Name, URL    string
	Size, Height int64
}
type Review struct{ Author, Title, Text string }
type Detail struct {
	Versions []Option
	Subs     []string
	Reviews  []Review
}
type Job struct {
	Src, Title, Status, Note string
	Done, Total              int64
	stop                     context.CancelFunc
}

var jobs = map[string]*Job{}
var jobMu sync.Mutex
var metaCache = map[string]Detail{}
var cacheMu sync.Mutex
var netClient = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 20 * time.Second, IdleConnTimeout: 30 * time.Second}, CheckRedirect: func(r *http.Request, v []*http.Request) error {
	if !remote(r.URL.String()) || len(v) > 7 {
		return errors.New("不支持该重定向")
	}
	return nil
}}

func request(ctx context.Context, s string) (*http.Response, error) {
	if !remote(s) {
		return nil, errors.New("只支持 HTTPS")
	}
	r, e := http.NewRequestWithContext(ctx, "GET", s, nil)
	if e != nil {
		return nil, errors.New("地址无效")
	}
	r.Header.Set("User-Agent", "Foyer/0.1 (Windows movie library)")
	res, e := netClient.Do(r)
	if e != nil {
		return nil, errors.New("无法连接片源，请检查网络或稍后重试")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("片源返回 HTTP %d", res.StatusCode)
	}
	return res, nil
}
func getJSON(s string, v any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r, e := request(ctx, s)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(v) != nil {
		return errors.New("片源数据不可读")
	}
	return nil
}
func search(q string) ([]Film, error) {
	q = strings.TrimSpace(q)
	if len([]rune(q)) < 1 || len([]rune(q)) > 100 {
		return nil, errors.New("请填写片名")
	}
	params := url.Values{"q": {`collection:feature_films AND mediatype:movies AND title:"` + strings.NewReplacer(`"`, " ", `\`, " ").Replace(q) + `"`}, "fl[]": {"identifier", "title", "year"}, "sort[]": {"downloads desc"}, "rows": {"36"}, "output": {"json"}}
	var b struct {
		Response struct {
			Docs []struct {
				Identifier  string
				Title, Year any
			}
		}
	}
	if e := getJSON("https://archive.org/advancedsearch.php?"+params.Encode(), &b); e != nil {
		return nil, e
	}
	a := []Film{}
	for _, m := range b.Response.Docs {
		if validID.MatchString(m.Identifier) {
			a = append(a, Film{Title: plain(m.Title), ID: m.Identifier, Src: "ia:" + m.Identifier, Year: plain(m.Year)})
		}
	}
	return a, nil
}

var tags = regexp.MustCompile(`<[^>]*>`)

func plain(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(fmt.Sprint(v), " ")))
}
func numeric(v any) int64 { i, _ := strconv.ParseInt(fmt.Sprint(v), 10, 64); return i }
func details(id, quality string) (Detail, error) {
	if !validID.MatchString(id) {
		return Detail{}, errors.New("无效的影片编号")
	}
	cacheMu.Lock()
	d, ok := metaCache[id]
	cacheMu.Unlock()
	if !ok {
		var b struct {
			Files []struct {
				Name                  string
				Size, Height, Private any
			}
			Reviews []struct{ Reviewer, Reviewtitle, Reviewbody any }
		}
		if e := getJSON("https://archive.org/metadata/"+id, &b); e != nil {
			return d, e
		}
		for _, f := range b.Files {
			name := f.Name
			if fmt.Sprint(f.Private) == "true" || strings.Contains(name, "..") || strings.ContainsAny(name, "\\\r\n") {
				continue
			}
			path := (&url.URL{Scheme: "https", Host: "archive.org", Path: "/download/" + id + "/" + name}).String()
			tag := strings.ToLower(name)
			if subtitle[ext(name)] {
				d.Subs = append(d.Subs, path)
			} else if video[ext(name)] && !strings.Contains(tag, "trailer") && !strings.Contains(tag, "sample") && !strings.Contains(tag, "_preview") {
				d.Versions = append(d.Versions, Option{name, path, numeric(f.Size), numeric(f.Height)})
			}
		}
		for _, r := range b.Reviews {
			if len(d.Reviews) == 24 {
				break
			}
			d.Reviews = append(d.Reviews, Review{plain(r.Reviewer), plain(r.Reviewtitle), plain(r.Reviewbody)})
		}
		cacheMu.Lock()
		if len(metaCache) >= 100 {
			metaCache = map[string]Detail{}
		}
		metaCache[id] = d
		cacheMu.Unlock()
	}
	d.Versions = append([]Option{}, d.Versions...)
	sort.SliceStable(d.Versions, func(i, j int) bool {
		a, b := d.Versions[i], d.Versions[j]
		if quality == "balanced" && (ext(a.Name) == ".mp4") != (ext(b.Name) == ".mp4") {
			return ext(a.Name) == ".mp4"
		}
		if quality == "small" && (a.Size > 0) != (b.Size > 0) {
			return a.Size > 0
		}
		if quality == "small" && a.Size > 0 && b.Size > 0 {
			return a.Size < b.Size
		}
		if a.Height != b.Height {
			return a.Height > b.Height
		}
		return a.Size > b.Size
	})
	return d, nil
}
func choose(d Detail, s string) string {
	for _, v := range d.Versions {
		if s == "" || s == v.URL {
			return v.URL
		}
	}
	return ""
}
func fetchSub(s string) (string, error) {
	u, e := url.Parse(s)
	if e != nil || !subtitle[ext(u.Path)] {
		return "", errors.New("字幕格式不支持")
	}
	path := filepath.Join(dataDir, hash(s)+ext(u.Path))
	if regular(path) {
		return path, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	r, e := request(ctx, s)
	if e != nil {
		return "", e
	}
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, 8<<20+1))
	if e != nil || len(b) > 8<<20 || len(b) == 0 || strings.HasPrefix(http.DetectContentType(b), "text/html") {
		return "", errors.New("字幕内容异常")
	}
	if e = os.WriteFile(path, b, 0600); e != nil {
		return "", e
	}
	return path, nil
}
func queue(f Film, c Config) error {
	if f.ID == "" && !remote(f.Src) {
		return errors.New("此影片已在本机")
	}
	if regular(f.Local) {
		return errors.New("已有本地副本")
	}
	jobMu.Lock()
	defer jobMu.Unlock()
	count := 0
	for _, j := range jobs {
		if j.Status == "running" {
			count++
			if j.Src == f.Src {
				return errors.New("正在下载")
			}
		}
	}
	if count >= 3 {
		return errors.New("已有 3 项下载，请稍后再试")
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &Job{Src: f.Src, Title: f.Title, Status: "running", stop: cancel}
	jobs[f.Src] = j
	go func() {
		defer cancel()
		err := download(ctx, j, f, c)
		jobMu.Lock()
		defer jobMu.Unlock()
		j.Status = "done"
		if err != nil {
			j.Status = "error"
			j.Note = err.Error()
			if ctx.Err() != nil {
				j.Status = "cancelled"
				j.Note = "下载已取消"
			}
		}
	}()
	return nil
}
func download(ctx context.Context, j *Job, f Film, c Config) error {
	s := f.Src
	var sub string
	if f.ID != "" {
		d, e := details(f.ID, c.Quality)
		if e != nil {
			return e
		}
		s = choose(d, f.Selected)
		if f.Sub == "" {
			sub = bestSub(d.Subs, c.Lang)
		}
	}
	if !remote(s) {
		return errors.New("没有可下载的版本")
	}
	u, _ := url.Parse(s)
	if !video[ext(u.Path)] {
		return errors.New("不支持的格式")
	}
	if e := os.MkdirAll(c.Folder, 0700); e != nil {
		return e
	}
	out := dest(c.Folder, f.Title, s, ext(u.Path))
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		return errors.New("同名文件已经存在，请从本地片库打开")
	}
	r, e := request(ctx, s)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if strings.HasPrefix(r.Header.Get("Content-Type"), "text/") {
		return errors.New("链接返回了网页，请改用视频直链")
	}
	file, e := os.CreateTemp(c.Folder, ".foyer-*.part")
	if e != nil {
		return e
	}
	defer os.Remove(file.Name())
	defer file.Close()
	jobMu.Lock()
	j.Total = r.ContentLength
	jobMu.Unlock()
	var count int64
	buf := make([]byte, 128*1024)
	idle := time.AfterFunc(90*time.Second, func() { r.Body.Close() })
	defer idle.Stop()
	for {
		n, err := r.Body.Read(buf)
		if n > 0 {
			idle.Reset(90 * time.Second)
			if count == 0 && strings.HasPrefix(http.DetectContentType(buf[:n]), "text/html") {
				return errors.New("片源返回了网页")
			}
			if _, e = file.Write(buf[:n]); e != nil {
				return e
			}
			count += int64(n)
			jobMu.Lock()
			j.Done = count
			jobMu.Unlock()
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return errors.New("下载中断，请重试")
		}
	}
	if count == 0 || r.ContentLength >= 0 && r.ContentLength != count {
		return errors.New("文件不完整")
	}
	if e = file.Close(); e != nil {
		return e
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, e = os.Stat(out); !os.IsNotExist(e) {
		return errors.New("目标已存在")
	}
	if e = os.Rename(file.Name(), out); e != nil {
		return e
	}
	if sub != "" {
		if path, err := fetchSub(sub); err == nil {
			b, _ := os.ReadFile(path)
			destSub := strings.TrimSuffix(out, ext(out)) + ext(path)
			if w, err := os.OpenFile(destSub, os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0600); err == nil {
				w.Write(b)
				w.Close()
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if x := get(f.Src); x != nil {
		x.Local = out
	}
	return save()
}
