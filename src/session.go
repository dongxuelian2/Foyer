package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var sessionRE = regexp.MustCompile(`^127\.0\.0\.1:[0-9]{1,5}$`)
var keyRE = regexp.MustCompile(`^[0-9a-f]{48}$`)

func reuse(path string) (bool, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return false, nil
	}
	host, token, ok := strings.Cut(string(b), " ")
	if !ok || !sessionRE.MatchString(host) || !keyRE.MatchString(token) {
		return false, nil
	}
	origin := "http://" + host
	cli := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(q Req) bool {
		data, _ := json.Marshal(q)
		r, _ := http.NewRequest("POST", origin+"/api", strings.NewReader(string(data)))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Foyer", token)
		res, err := cli.Do(r)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		if q.Op == "ping" {
			var pong bool
			return res.StatusCode == 200 && json.NewDecoder(res.Body).Decode(&pong) == nil && pong
		}
		return res.StatusCode == 200
	}
	if !send(Req{Op: "ping"}) {
		return false, nil
	}
	for _, p := range os.Args[1:] {
		if filepath.IsAbs(p) && video[ext(p)] {
			send(Req{Op: "add", Film: Film{Src: p}})
		}
	}
	return true, show(origin + "/#" + token)
}
