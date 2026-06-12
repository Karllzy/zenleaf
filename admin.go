package main

import (
	"crypto/hmac"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const sessionCookie = "zl_sess"

// ---------- 会话 ----------

func (a *App) isLoggedIn(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	expStr, sig, ok := strings.Cut(c.Value, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(a.store.Sign("sess|"+expStr)))
}

func (a *App) setSession(w http.ResponseWriter) {
	exp := time.Now().Add(30 * 24 * time.Hour).Unix()
	expStr := strconv.FormatInt(exp, 10)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: expStr + "." + a.store.Sign("sess|"+expStr),
		Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: 30 * 24 * 3600,
	})
}

func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.isLoggedIn(r) {
			http.Redirect(w, r, "/admin/login?next="+url.QueryEscape(r.URL.Path), http.StatusFound)
			return
		}
		next(w, r)
	}
}

// ---------- 登录 ----------

func (a *App) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "login", "登录", "", map[string]any{"Next": r.URL.Query().Get("next")})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !a.store.CheckAdminPassword(r.FormValue("password")) {
		time.Sleep(800 * time.Millisecond) // 简单防爆破
		a.render(w, r, "login", "登录", "", map[string]any{"Flash": "密码不对，再试试", "Next": r.FormValue("next")})
		return
	}
	a.setSession(w)
	next := r.FormValue("next")
	if next == "" || !strings.HasPrefix(next, "/") {
		next = "/admin"
	}
	http.Redirect(w, r, next, http.StatusFound)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/", http.StatusFound)
}

// ---------- 后台首页 ----------

func (a *App) handleAdmin(w http.ResponseWriter, r *http.Request) {
	views, uniques, total := a.store.TodayStats()
	posts, _ := a.store.ListPosts(true, "", 5)
	count, _ := a.store.CountPosts()
	a.render(w, r, "admin", "管理后台", "admin", map[string]any{
		"Views": views, "Uniques": uniques, "Total": total,
		"PostCount": count, "Recent": posts,
	})
}

// ---------- 文章管理 ----------

func (a *App) handleAdminPosts(w http.ResponseWriter, r *http.Request) {
	posts, _ := a.store.ListPosts(true, "", 0)
	a.render(w, r, "admin_posts", "文章管理", "admin", map[string]any{
		"Posts": posts, "Flash": r.URL.Query().Get("msg"),
	})
}

func (a *App) handleAdminEdit(w http.ResponseWriter, r *http.Request) {
	p := &Post{Visibility: "public", PublishedAt: time.Now().Format("2006-01-02")}
	if idStr := r.PathValue("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		if got, err := a.store.GetPostByID(id); err == nil {
			p = got
		}
	}
	a.render(w, r, "admin_edit", "编辑文章", "admin", map[string]any{"Post": p})
}

func (a *App) handleAdminSave(w http.ResponseWriter, r *http.Request) {
	slug := sanitizeSlug(r.FormValue("slug"))
	body := strings.ReplaceAll(r.FormValue("body_md"), "\r\n", "\n")
	p := &Post{
		Slug: slug, Title: strings.TrimSpace(r.FormValue("title")),
		Summary: strings.TrimSpace(r.FormValue("summary")),
		Tags:    strings.TrimSpace(r.FormValue("tags")),
		Cover:   strings.TrimSpace(r.FormValue("cover")),
		BodyMD:  body, BodyHTML: renderMarkdown(body, slug),
		Visibility:  r.FormValue("visibility"),
		PublishedAt: r.FormValue("published_at"),
	}
	if p.Title == "" || p.Slug == "" {
		http.Error(w, "标题和 slug 不能为空", 400)
		return
	}
	if err := a.store.UpsertPost(p); err != nil {
		http.Error(w, "保存失败: "+err.Error(), 500)
		return
	}
	if err := a.store.SetFeatured(p.ID, r.FormValue("featured") == "1"); err != nil {
		http.Error(w, "保存精选状态失败: "+err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/admin/posts?msg="+url.QueryEscape("已保存《"+p.Title+"》"), http.StatusFound)
}

func (a *App) handleAdminDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if p, err := a.store.GetPostByID(id); err == nil {
		// 同时清理文章的媒体目录
		dir := filepath.Join(a.uploads, p.Slug)
		if abs, err := filepath.Abs(dir); err == nil && strings.HasPrefix(abs, mustAbs(a.uploads)+string(os.PathSeparator)) {
			os.RemoveAll(dir)
		}
		a.store.DeletePost(id)
	}
	http.Redirect(w, r, "/admin/posts?msg="+url.QueryEscape("已删除"), http.StatusFound)
}

func mustAbs(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func (a *App) handleAdminVisibility(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	v := r.FormValue("visibility")
	if v == "public" || v == "unlisted" || v == "private" {
		a.store.SetVisibility(id, v)
	}
	http.Redirect(w, r, "/admin/posts", http.StatusFound)
}

// ---------- 上传 ----------

func (a *App) handleUploadPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_upload", "上传发布", "admin", nil)
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(512 << 20); err != nil { // 最大 512MB，方便传视频
		http.Error(w, "上传失败: "+err.Error(), 400)
		return
	}
	var report []string
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			report = append(report, "❌ "+fh.Filename+": "+err.Error())
			continue
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			report = append(report, "❌ "+fh.Filename+": "+err.Error())
			continue
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		switch ext {
		case ".zip":
			lines, err := a.ImportZip(data)
			if err != nil {
				report = append(report, "❌ "+fh.Filename+": "+err.Error())
			} else {
				report = append(report, lines...)
			}
		case ".md", ".markdown":
			line, err := a.ImportMarkdown(fh.Filename, data)
			if err != nil {
				report = append(report, "❌ "+fh.Filename+": "+err.Error())
			} else {
				report = append(report, line)
			}
		default:
			report = append(report, fmt.Sprintf("⚠️ 跳过 %s（只支持 .zip / .md）", fh.Filename))
		}
	}
	if len(report) == 0 {
		report = append(report, "没有收到文件")
	}
	a.render(w, r, "admin_upload", "上传发布", "admin", map[string]any{"Report": report})
}

// ---------- 流量统计 ----------

func (a *App) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	days := 30
	stats, _ := a.store.DailyStats(days)
	topPaths, _ := a.store.TopPaths(days, 10)
	topRefs, _ := a.store.TopReferrers(days, 10)
	maxViews := 1
	totalViews := 0
	for _, d := range stats {
		totalViews += d.Views
		if d.Views > maxViews {
			maxViews = d.Views
		}
	}
	type bar struct {
		Day     string
		Label   string
		Views   int
		Uniques int
		Pct     int
		UPct    int
	}
	var bars []bar
	for _, d := range stats {
		label := d.Day[5:] // MM-DD
		bars = append(bars, bar{
			Day: d.Day, Label: label, Views: d.Views, Uniques: d.Uniques,
			Pct: d.Views * 100 / maxViews, UPct: d.Uniques * 100 / maxViews,
		})
	}
	views, uniques, total := a.store.TodayStats()
	a.render(w, r, "admin_analytics", "流量统计", "admin", map[string]any{
		"Bars": bars, "TopPaths": topPaths, "TopRefs": topRefs,
		"Views": views, "Uniques": uniques, "Total": total, "Total30": totalViews,
	})
}

// ---------- 设置 ----------

func (a *App) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_settings", "设置", "admin", nil)
}

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	old, pw1, pw2 := r.FormValue("old"), r.FormValue("new1"), r.FormValue("new2")
	flash := ""
	switch {
	case !a.store.CheckAdminPassword(old):
		flash = "当前密码不对"
	case len(pw1) < 8:
		flash = "新密码至少 8 位"
	case pw1 != pw2:
		flash = "两次输入的新密码不一致"
	default:
		if err := a.store.SetAdminPassword(pw1); err != nil {
			flash = "保存失败: " + err.Error()
		} else {
			flash = "✅ 密码已更新"
		}
	}
	a.render(w, r, "admin_settings", "设置", "admin", map[string]any{"Flash": flash})
}
