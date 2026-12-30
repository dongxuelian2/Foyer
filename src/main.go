package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed app.html
var page string

type Req struct {
	Op, Text, Mode, Seek string
	Film                 Film
	Config               Config
}

func api(q Req) (any, error) {
	switch q.Op {
	case "state":
		mu.Lock()
		defer mu.Unlock()
		return Library{db.Config, append([]Film{}, db.Films...)}, nil
	case "jobs":
		jobMu.Lock()
		defer jobMu.Unlock()
		list := []Job{}
		for _, j := range jobs {
			list = append(list, *j)
		}
		return list, nil
	case "cancel":
		jobMu.Lock()
		defer jobMu.Unlock()
		if j := jobs[q.Text]; j != nil {
			j.stop()
		}
		return "正在取消", nil
	case "pick":
		switch q.Mode {
		case "player", "dir", "sub", "folder", "file":
			return pick(q.Mode)
		}
		return nil, errors.New("无效操作")
	case "config":
		c := q.Config
		if c.Player != "" && !playerOK(c.Player) {
			return nil, errors.New("请指定 PotPlayer 程序的完整路径")
		}
		if !filepath.IsAbs(c.Folder) || strings.HasPrefix(c.Folder, `\\`) {
			return nil, errors.New("下载目录需要本机绝对路径")
		}
		if strings.ContainsAny(c.Profile+c.Night+c.UHD, "\r\n\"") {
			return nil, errors.New("配置名不能有引号或换行")
		}
		mu.Lock()
		defer mu.Unlock()
		db.Config = c
		return "偏好已保存", save()
	case "folder":
		a, e := scan(q.Text)
		if e != nil {
			return nil, e
		}
		mu.Lock()
		defer mu.Unlock()
		seen := map[string]bool{}
		for _, f := range db.Films {
			seen[strings.ToLower(f.Src)] = true
			seen[strings.ToLower(f.Local)] = true
		}
		n := 0
		for _, f := range a {
			if !seen[strings.ToLower(f.Src)] {
				db.Films = append(db.Films, f)
				n++
			}
		}
		return n, save()
	case "search":
		return search(q.Text)
	case "remove":
		mu.Lock()
		defer mu.Unlock()
		for i, f := range db.Films {
			if f.Src == q.Text {
				db.Films = append(db.Films[:i], db.Films[i+1:]...)
				break
			}
		}
		return "已从片库移除，原文件保留", save()
	case "ping":
		return true, nil
	}
	f, e := sanitize(q.Film)
	if e != nil {
		return nil, e
	}
	mu.Lock()
	c := db.Config
	if old := get(f.Src); old != nil {
		f = *old
	}
	mu.Unlock()
	switch q.Op {
	case "detail":
		d := Detail{}
		if f.ID != "" {
			return details(f.ID, c.Quality)
		}
		if !remote(f.Src) {
			d.Subs = sidecars(f.Src)
		}
		return d, nil
	case "sub":
		s := q.Text
		if s != "" && s != "-" && (!subtitle[ext(s)] || (!remote(s) && (!filepath.IsAbs(s) || !regular(s)))) {
			return nil, errors.New("请选择可读取的字幕")
		}
		mu.Lock()
		defer mu.Unlock()
		x := put(f)
		x.Sub = s
		return *x, save()
	case "version":
		if q.Text != "" {
			d, e := details(f.ID, c.Quality)
			if e != nil {
				return nil, e
			}
			if choose(d, q.Text) == "" {
				return nil, errors.New("该版本不可用")
			}
		}
		mu.Lock()
		defer mu.Unlock()
		x := put(f)
		x.Selected = q.Text
		x.Local = ""
		return *x, save()
	case "star", "add":
		mu.Lock()
		defer mu.Unlock()
		x := put(f)
		if q.Op == "star" {
			x.Star = !x.Star
		}
		return *x, save()
	case "play":
		msg, e := startPlay(f, c, q.Seek)
		if e != nil {
			return nil, e
		}
		mu.Lock()
		defer mu.Unlock()
		x := put(f)
		x.Played = time.Now().UnixMilli()
		return msg, save()
	case "download":
		mu.Lock()
		put(f)
		e := save()
		mu.Unlock()
		if e != nil {
			return nil, e
		}
		return "已加入下载", queue(f, c)
	}
	return nil, errors.New("无效操作")
}

var last atomic.Int64

func handler(host, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; form-action 'none'")
		if r.Host != host {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(page))
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api" || r.Header.Get("X-Foyer") != token || r.Header.Get("Origin") != "http://"+host {
			http.Error(w, "Forbidden", 403)
			return
		}
		var q Req
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&q) != nil {
			http.Error(w, "Bad Request", 400)
			return
		}
		last.Store(time.Now().Unix())
		v, e := api(q)
		w.Header().Set("Content-Type", "application/json")
		if e != nil {
			w.WriteHeader(400)
			v = map[string]string{"error": e.Error()}
		}
		json.NewEncoder(w).Encode(v)
	})
}
func start() error {
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "Foyer")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	session := filepath.Join(dir, "active")
	if ok, e := reuse(session); ok {
		return e
	}
	if e := initDB(); e != nil {
		return e
	}
	mu.Lock()
	for _, p := range os.Args[1:] {
		if f, e := sanitize(Film{Src: p}); e == nil {
			put(f)
		}
	}
	if len(os.Args) > 1 {
		save()
	}
	mu.Unlock()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	key := make([]byte, 24)
	rand.Read(key)
	token := hex.EncodeToString(key)
	host := l.Addr().String()
	if err = os.WriteFile(session, []byte(host+" "+token), 0600); err != nil {
		return err
	}
	defer os.Remove(session)
	srv := &http.Server{Handler: handler(host, token), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 20 * time.Second}
	last.Store(time.Now().Unix())
	go func() {
		for range time.Tick(15 * time.Second) {
			if time.Now().Unix()-last.Load() < 180 {
				continue
			}
			jobMu.Lock()
			busy := false
			for _, j := range jobs {
				if j.Status == "running" {
					busy = true
					break
				}
			}
			jobMu.Unlock()
			if !busy {
				srv.Close()
				return
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	if e = show("http://" + host + "/#" + token); e != nil {
		srv.Close()
		return e
	}
	return <-done
}
func main() {
	if e := start(); e != nil && !errors.Is(e, http.ErrServerClosed) {
		alert(e.Error())
	}
}
