package main

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
)

// track 记录公开页面的访问（流量统计）
func (a *App) track(r *http.Request) {
	ip := r.Header.Get("X-Forwarded-For")
	if ip != "" {
		ip = strings.TrimSpace(strings.Split(ip, ",")[0])
	} else {
		ip, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	ref := r.Referer()
	if strings.Contains(ref, r.Host) {
		ref = ""
	}
	go a.store.TrackView(r.URL.Path, ref, ip, r.UserAgent())
}

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	a.track(r)
	featured, _ := a.store.ListFeaturedPosts(3)
	recent, _ := a.store.ListPosts(false, "", 3)
	a.render(w, r, "index", "Zhenye Li · 李振业", "home", map[string]any{
		"FeaturedPosts": featured,
		"RecentPosts":   recent,
	})
}

func (a *App) handleBlog(w http.ResponseWriter, r *http.Request) {
	a.track(r)
	tag := r.URL.Query().Get("tag")
	posts, _ := a.store.ListPosts(a.isLoggedIn(r), tag, 0)
	a.render(w, r, "blog", "博客 · Zhenye Li", "blog", map[string]any{
		"Posts": posts, "Tag": tag,
	})
}

func (a *App) handlePost(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	p, err := a.store.GetPost(slug)
	if err != nil || (p.Visibility == "private" && !a.isLoggedIn(r)) {
		http.NotFound(w, r)
		return
	}
	a.track(r)
	a.render(w, r, "post", p.Title+" · Zhenye Li", "blog", map[string]any{
		"Post": p,
	})
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	a.track(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var posts []*Post
	if q != "" {
		posts, _ = a.store.SearchPosts(q, a.isLoggedIn(r))
	}
	a.render(w, r, "search", "搜索 · Zhenye Li", "search", map[string]any{
		"Query": q, "Posts": posts,
	})
}

// handleAPISearch 为搜索页提供即时搜索 JSON
func (a *App) handleAPISearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	posts, _ := a.store.SearchPosts(q, a.isLoggedIn(r))
	type item struct {
		Slug, Title, Summary, Date, Tags string
	}
	out := []item{}
	for _, p := range posts {
		out = append(out, item{p.Slug, p.Title, p.Summary, p.PublishedAt, p.Tags})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(out)
}

func (a *App) handleDash(w http.ResponseWriter, r *http.Request) {
	views, uniques, total := a.store.TodayStats()
	posts, _ := a.store.ListPosts(true, "", 0)
	var private []*Post
	for _, p := range posts {
		if p.Visibility != "public" {
			private = append(private, p)
		}
	}
	a.render(w, r, "dash", "Dashboard · Zhenye Li", "dash", map[string]any{
		"Views": views, "Uniques": uniques, "Total": total,
		"PostCount": len(posts), "Private": private,
	})
}
