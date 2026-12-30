package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Film struct {
	Title, Src, ID, Year, Sub, Local, Selected string
	Played                                     int64
	Star                                       bool
}
type Config struct {
	Player, Folder, Lang, Quality, Profile, Night, UHD string
	New                                                bool
}
type Library struct {
	Config Config
	Films  []Film
}

var dataDir string
var db Library
var mu sync.Mutex
var video = map[string]bool{".mp4": true, ".mkv": true, ".mov": true, ".avi": true, ".webm": true, ".m4v": true, ".ts": true, ".m2ts": true, ".wmv": true, ".flv": true, ".mpg": true, ".mpeg": true, ".ogv": true}
var subtitle = map[string]bool{".srt": true, ".ass": true, ".ssa": true, ".vtt": true}

func ext(s string) string  { return strings.ToLower(filepath.Ext(s)) }
func stem(s string) string { return strings.TrimSuffix(filepath.Base(s), filepath.Ext(s)) }
func regular(s string) bool {
	if s == "" || strings.HasPrefix(s, `\\`) {
		return false
	}
	v, e := os.Stat(s)
	return e == nil && v.Mode().IsRegular()
}
func playerOK(s string) bool {
	n := strings.ToLower(filepath.Base(s))
	return (n == "potplayermini64.exe" || n == "potplayermini.exe" || n == "potplayer.exe") && filepath.IsAbs(s) && regular(s)
}
func detect() string {
	for _, v := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		base := os.Getenv(v)
		if base == "" {
			continue
		}
		for _, p := range []string{"DAUM/PotPlayer", "PotPlayer", "Programs/PotPlayer"} {
			for _, n := range []string{"PotPlayerMini64.exe", "PotPlayerMini.exe", "PotPlayer.exe"} {
				f := filepath.Join(base, p, n)
				if playerOK(f) {
					return f
				}
			}
		}
	}
	return ""
}
func initDB() error {
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	dir, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	dataDir = filepath.Join(dir, "Foyer")
	if e = os.MkdirAll(dataDir, 0700); e != nil {
		return e
	}
	db = Library{Config: Config{Player: detect(), Folder: filepath.Join(home, "Videos", "Foyer"), Lang: "zh", Quality: "balanced"}, Films: []Film{}}
	b, e := os.ReadFile(filepath.Join(dataDir, "library.json"))
	if os.IsNotExist(e) {
		return save()
	}
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, &db); e != nil {
		return e
	}
	for i := range db.Films {
		if db.Films[i].Local != "" && !regular(db.Films[i].Local) {
			db.Films[i].Local = ""
		}
	}
	if !playerOK(db.Config.Player) {
		db.Config.Player = detect()
	}
	return nil
}
func save() error {
	b, e := json.MarshalIndent(db, "", "  ")
	if e != nil {
		return e
	}
	p := filepath.Join(dataDir, "library.json")
	if e = os.WriteFile(p+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(p+".tmp", p)
}
func get(s string) *Film {
	for i := range db.Films {
		if db.Films[i].Src == s {
			return &db.Films[i]
		}
	}
	return nil
}
func put(f Film) *Film {
	if old := get(f.Src); old != nil {
		return old
	}
	db.Films = append(db.Films, f)
	return &db.Films[len(db.Films)-1]
}
func remote(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(s, "\r\n\"")
}

var validID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,150}$`)

func sanitize(f Film) (Film, error) {
	f.Title = strings.TrimSpace(f.Title)
	if f.ID != "" && validID.MatchString(f.ID) {
		if f.Title == "" {
			f.Title = f.ID
		}
		return Film{Title: f.Title, Src: "ia:" + f.ID, ID: f.ID, Year: f.Year}, nil
	}
	s := strings.TrimSpace(f.Src)
	if remote(s) {
		u, _ := url.Parse(s)
		if !video[ext(u.Path)] {
			return Film{}, errors.New("需要以 MP4、MKV 等视频扩展名结尾的 HTTPS 文件地址，可带查询参数")
		}
		if f.Title == "" {
			f.Title = stem(u.Path)
		}
	} else {
		s = strings.Trim(s, "\"")
		if !filepath.IsAbs(s) || !video[ext(s)] || !regular(s) {
			return Film{}, errors.New("请选择本机视频文件，或粘贴 HTTPS 视频直链")
		}
		s = filepath.Clean(s)
		if f.Title == "" {
			f.Title = stem(s)
		}
	}
	return Film{Title: f.Title, Src: s}, nil
}
func scan(root string) ([]Film, error) {
	if !filepath.IsAbs(root) || strings.HasPrefix(root, `\\`) {
		return nil, errors.New("请选择本机文件夹")
	}
	var fs []Film
	e := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if p == root && err != nil {
			return err
		}
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "$")) {
				return filepath.SkipDir
			}
			return nil
		}
		if video[ext(p)] {
			fs = append(fs, Film{Title: stem(p), Src: p})
			if len(fs) >= 5000 {
				return filepath.SkipAll
			}
		}
		return nil
	})
	return fs, e
}

var episodeRE = regexp.MustCompile("(?i)^[ ._-]+(s[0-9]+e[0-9]+|e[p]?[0-9]+|[0-9]{1,3}($|[ ._-]))")

func sidecars(path string) []string {
	var found []string
	base := strings.ToLower(stem(path))
	for _, folder := range []string{"", "Subs", "Subtitles", "字幕"} {
		dir := filepath.Join(filepath.Dir(path), folder)
		entries, _ := os.ReadDir(dir)
		for _, f := range entries {
			if f.IsDir() || !subtitle[ext(f.Name())] || f.Type()&os.ModeSymlink != 0 {
				continue
			}
			n := strings.ToLower(stem(f.Name()))
			suffix, ok := strings.CutPrefix(n, base)
			if ok && (suffix == "" || (strings.ContainsAny(suffix[:1], ".-_ [(") && !episodeRE.MatchString(suffix))) {
				found = append(found, filepath.Join(dir, f.Name()))
			}
		}
	}
	return found
}
func subRank(s, lang string) int {
	u, _ := url.Parse(s)
	if u != nil && u.Scheme == "https" {
		s = u.Path
	}
	n := "." + strings.ToLower(stem(s)) + "."
	match := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(n, p) {
				return true
			}
		}
		return false
	}
	sc := 10
	zh := match(".zh.", ".zho.", ".chi.", "chs", "zh-cn", "zh-hans", "简体", "简中", "中文", "双语", "中英")
	tw := match("cht", "zh-tw", "zh-hant", "繁体", "繁中")
	en := match(".en.", ".eng.", "english", "英文", "中英")
	if zh || tw {
		sc = 50
	}
	if zh && lang == "zh" || tw && lang == "tw" || en && lang == "en" || lang == "dual" && (match("双语", "中英") || en && (zh || tw)) {
		sc = 100
	}
	if match("forced", "仅特效") {
		sc -= 8
	}
	return sc
}
func bestSub(paths []string, lang string) string {
	if len(paths) == 0 || lang == "off" {
		return ""
	}
	p := append([]string{}, paths...)
	sort.SliceStable(p, func(i, j int) bool { return subRank(p[i], lang) > subRank(p[j], lang) })
	return p[0]
}

var seekRE = regexp.MustCompile(`^\d{2}:[0-5]\d:[0-5]\d$`)
var hdRE = regexp.MustCompile(`(?i)(2160p|\b4k\b|\buhd\b)`)

func args(c Config, s, sub, seek string, h int) []string {
	a := []string{s}
	if sub != "" {
		a = append(a, "/sub="+sub)
	}
	if c.New {
		a = append(a, "/new")
	}
	if seekRE.MatchString(seek) {
		a = append(a, "/seek="+seek)
	}
	profile := c.Profile
	if c.UHD != "" && hdRE.MatchString(filepath.Base(s)) {
		profile = c.UHD
	}
	if c.Night != "" && (h >= 22 || h < 7) {
		profile = c.Night
	}
	if profile != "" {
		a = append(a, "config="+profile)
	}
	return a
}
func hash(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))[:16] }
func dest(dir, title, source, suffix string) string {
	n := []rune(strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, title))
	if len(n) > 60 {
		n = n[:60]
	}
	return filepath.Join(dir, "Foyer - "+string(n)+" - "+hash(source)+suffix)
}
func startPlay(f Film, c Config, seek string) (string, error) {
	if !playerOK(c.Player) {
		return "", errors.New("请在设置里定位 PotPlayerMini64.exe 或 PotPlayerMini.exe")
	}
	target := f.Src
	var subs []string
	var warning string
	if regular(f.Local) {
		target = f.Local
	} else if f.ID != "" {
		d, e := details(f.ID, c.Quality)
		if e != nil {
			return "", e
		}
		target = choose(d, f.Selected)
		if target == "" {
			return "", errors.New("此条目没有可直放的影片，请更换片源")
		}
		subs = d.Subs
	}
	if !remote(target) {
		if !regular(target) {
			return "", errors.New("找不到原文件，请检查磁盘或重新添加")
		}
		subs = sidecars(target)
	}
	sub := f.Sub
	if sub == "-" {
		sub = ""
	} else if sub == "" {
		sub = bestSub(subs, c.Lang)
	}
	if remote(sub) {
		s, e := fetchSub(sub)
		if e != nil {
			warning = " · 字幕下载失败，使用播放器默认字幕"
		}
		sub = s
	}
	if sub != "" && (!regular(sub) || !subtitle[ext(sub)]) {
		sub = ""
		warning = " · 外挂字幕不可用"
	}
	e := launch(c.Player, args(c, target, sub, seek, time.Now().Hour()))
	if e != nil {
		return "", e
	}
	if sub != "" {
		warning = " · 已指定 " + filepath.Base(sub)
	}
	return "已发送到 PotPlayer" + warning, nil
}
