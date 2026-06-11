// ZenLeaf — 个人主页 / 博客 / 私人 Dashboard
// 单二进制 Go 后端：SQLite(FTS5) + goldmark + 液态玻璃前端
package main

import (
	"embed"
	"flag"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed web
var embeddedWeb embed.FS

type App struct {
	store   *Store
	webFS   fs.FS
	dev     bool // web 目录存在于磁盘时实时重载模板，方便改样式
	uploads string
	tmpl    map[string]*template.Template
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8000", "监听地址")
	dataDir := flag.String("data", "data", "数据目录（数据库 + 上传文件）")
	flag.Parse()

	uploads := filepath.Join(*dataDir, "uploads")
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		log.Fatal(err)
	}

	store, err := OpenStore(filepath.Join(*dataDir, "site.db"))
	if err != nil {
		log.Fatal(err)
	}
	if pw, err := store.EnsureAdminPassword(); err != nil {
		log.Fatal(err)
	} else if pw != "" {
		log.Printf("┌─────────────────────────────────────────────┐")
		log.Printf("│ 首次运行，管理员初始密码: %s", pw)
		log.Printf("│ 登录 /admin 后请在“设置”中修改密码           │")
		log.Printf("└─────────────────────────────────────────────┘")
	}

	app := &App{store: store, uploads: uploads, tmpl: map[string]*template.Template{}}
	if err := store.ReindexFTS(); err != nil {
		log.Printf("重建全文索引失败: %v", err)
	}

	// 磁盘上有 web/ 目录则用磁盘（开发模式，改完刷新即生效），否则用编译进二进制的版本。
	// 依次找：当前目录、可执行文件所在目录。
	webDirs := []string{"web"}
	if exe, err := os.Executable(); err == nil {
		webDirs = append(webDirs, filepath.Join(filepath.Dir(exe), "web"))
	}
	for _, dir := range webDirs {
		if st, err := os.Stat(filepath.Join(dir, "templates")); err == nil && st.IsDir() {
			app.webFS = os.DirFS(dir)
			app.dev = true
			log.Printf("开发模式：从磁盘 %s 加载模板与静态文件", dir)
			break
		}
	}
	if app.webFS == nil {
		sub, _ := fs.Sub(embeddedWeb, "web")
		app.webFS = sub
	}
	if err := app.parseTemplates(); err != nil {
		log.Fatal(err)
	}
	app.seedWelcomePost()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           app.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("ZenLeaf 已启动: http://%s", *addr)
	log.Fatal(srv.ListenAndServe())
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()

	// 公开页面
	mux.HandleFunc("GET /{$}", a.handleHome)
	mux.HandleFunc("GET /blog", a.handleBlog)
	mux.HandleFunc("GET /blog/{slug}", a.handlePost)
	mux.HandleFunc("GET /search", a.handleSearch)
	mux.HandleFunc("GET /api/search", a.handleAPISearch)

	// 静态与媒体文件
	staticFS, _ := fs.Sub(a.webFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", a.cacheControl(http.FileServerFS(staticFS))))
	mux.HandleFunc("GET /media/", a.handleMedia)

	// 私人区域
	mux.HandleFunc("GET /dash", a.requireAuth(a.handleDash))

	// 管理后台
	mux.HandleFunc("GET /admin/login", a.handleLoginPage)
	mux.HandleFunc("POST /admin/login", a.handleLogin)
	mux.HandleFunc("POST /admin/logout", a.handleLogout)
	mux.HandleFunc("GET /admin", a.requireAuth(a.handleAdmin))
	mux.HandleFunc("GET /admin/posts", a.requireAuth(a.handleAdminPosts))
	mux.HandleFunc("GET /admin/posts/new", a.requireAuth(a.handleAdminEdit))
	mux.HandleFunc("GET /admin/posts/{id}/edit", a.requireAuth(a.handleAdminEdit))
	mux.HandleFunc("POST /admin/posts/save", a.requireAuth(a.handleAdminSave))
	mux.HandleFunc("POST /admin/posts/{id}/delete", a.requireAuth(a.handleAdminDelete))
	mux.HandleFunc("POST /admin/posts/{id}/visibility", a.requireAuth(a.handleAdminVisibility))
	mux.HandleFunc("GET /admin/upload", a.requireAuth(a.handleUploadPage))
	mux.HandleFunc("POST /admin/upload", a.requireAuth(a.handleUpload))
	mux.HandleFunc("GET /admin/analytics", a.requireAuth(a.handleAnalytics))
	mux.HandleFunc("GET /admin/settings", a.requireAuth(a.handleSettingsPage))
	mux.HandleFunc("POST /admin/settings", a.requireAuth(a.handleSettings))

	return mux
}

// cacheControl 静态资源缓存；开发模式下禁用，改样式即时生效
func (a *App) cacheControl(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.dev {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		h.ServeHTTP(w, r)
	})
}

// handleMedia 提供上传的图片/视频，禁止目录列表
func (a *App) handleMedia(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/media/")
	if rel == "" || strings.HasSuffix(rel, "/") || strings.Contains(rel, "..") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, filepath.Join(a.uploads, filepath.FromSlash(rel)))
}

func (a *App) parseTemplates() error {
	pages := []string{
		"index", "blog", "post", "search", "dash", "login",
		"admin", "admin_posts", "admin_edit", "admin_upload", "admin_analytics", "admin_settings",
	}
	funcs := template.FuncMap{
		"safe": func(s string) template.HTML { return template.HTML(s) },
	}
	for _, p := range pages {
		t, err := template.New("base.html").Funcs(funcs).
			ParseFS(a.webFS, "templates/base.html", "templates/"+p+".html")
		if err != nil {
			return err
		}
		a.tmpl[p] = t
	}
	return nil
}

type PageData struct {
	Title    string
	Active   string
	LoggedIn bool
	Flash    string
	Data     map[string]any
}

func (a *App) render(w http.ResponseWriter, r *http.Request, page, title, active string, data map[string]any) {
	if a.dev {
		if err := a.parseTemplates(); err != nil {
			http.Error(w, "模板错误: "+err.Error(), 500)
			return
		}
	}
	if data == nil {
		data = map[string]any{}
	}
	pd := PageData{Title: title, Active: active, LoggedIn: a.isLoggedIn(r), Data: data}
	if f, ok := data["Flash"].(string); ok {
		pd.Flash = f
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl[page].ExecuteTemplate(w, "base.html", pd); err != nil {
		log.Printf("渲染 %s 失败: %v", page, err)
	}
}

// seedWelcomePost 首次运行时写入一篇示例文章，方便预览效果
func (a *App) seedWelcomePost() {
	n, err := a.store.CountPosts()
	if err != nil || n > 0 {
		return
	}
	md := `欢迎来到我的新主页！这是一篇示例文章，展示 Markdown 渲染效果。

## 它能做什么

在后台「上传」页面丢一个 **Markdown 压缩包**（.zip，可包含图片和视频），
就会自动转换成像这样的网页。也可以直接在后台在线编辑。

- 支持 GFM：表格、任务列表、删除线
- 支持图片、视频（直接写 ` + "`<video src=\"demo.mp4\" controls></video>`" + ` 即可）
- 全文搜索由 SQLite FTS5 驱动

## 代码示例

` + "```go" + `
func main() {
	fmt.Println("Hello, ZenLeaf!")
}
` + "```" + `

| 功能 | 状态 |
| ---- | ---- |
| Markdown 一键发布 | ✅ |
| 全文搜索 | ✅ |
| 流量统计 | ✅ |

> 这篇文章可以在后台删除或编辑。`
	html := renderMarkdown(md, "welcome")
	a.store.UpsertPost(&Post{
		Slug: "welcome", Title: "你好，ZenLeaf 👋", Summary: "新主页的第一篇文章：Markdown 压缩包一键发布、全文搜索、流量统计。",
		Tags: "站点, 杂记", BodyMD: md, BodyHTML: html,
		Visibility: "public", PublishedAt: time.Now().Format("2006-01-02"),
	})
}
