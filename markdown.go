package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	ghtml "github.com/yuin/goldmark/renderer/html"
)

var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(ghtml.WithUnsafe()), // 允许在自己的文章里写 <video> 等 HTML
)

// renderMarkdown 渲染 Markdown 并把相对路径的资源指到 /media/<slug>/
func renderMarkdown(src, slug string) string {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "<p>渲染失败: " + html.EscapeString(err.Error()) + "</p>"
	}
	return rewriteAssetURLs(buf.String(), slug)
}

var assetAttrRe = regexp.MustCompile(`(src|href|poster)="([^"]+)"`)

func rewriteAssetURLs(htmlStr, slug string) string {
	return assetAttrRe.ReplaceAllStringFunc(htmlStr, func(m string) string {
		parts := assetAttrRe.FindStringSubmatch(m)
		attr, val := parts[1], parts[2]
		low := strings.ToLower(val)
		for _, p := range []string{"http://", "https://", "//", "/", "#", "mailto:", "tel:", "data:"} {
			if strings.HasPrefix(low, p) {
				return m
			}
		}
		val = strings.TrimPrefix(val, "./")
		return fmt.Sprintf(`%s="/media/%s/%s"`, attr, slug, val)
	})
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

func stripHTML(s string) string {
	return html.UnescapeString(tagRe.ReplaceAllString(s, " "))
}

// ---------- Front matter ----------

type frontMatter struct {
	Title, Date, Tags, Summary, Slug, Cover, Visibility string
}

// parseFrontMatter 解析形如 "---\nkey: value\n---" 的头部，返回元信息与正文
func parseFrontMatter(src string) (frontMatter, string) {
	var fm frontMatter
	src = strings.TrimPrefix(src, "\uFEFF")
	if !strings.HasPrefix(src, "---") {
		return fm, src
	}
	rest := src[3:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return fm, src
	}
	head, body := rest[:end], rest[end+4:]
	for _, line := range strings.Split(head, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		v = strings.Trim(v, "[]")
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "title":
			fm.Title = v
		case "date":
			if len(v) >= 10 {
				v = v[:10]
			}
			fm.Date = v
		case "tags", "tag", "categories":
			fm.Tags = v
		case "summary", "description", "excerpt":
			fm.Summary = v
		case "slug":
			fm.Slug = v
		case "cover", "image":
			fm.Cover = v
		case "visibility":
			fm.Visibility = v
		case "draft":
			if v == "true" {
				fm.Visibility = "private"
			}
		}
	}
	return fm, strings.TrimLeft(body, "\n")
}

var (
	h1Re      = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	mdSyntax  = regexp.MustCompile("[#*`>\\[\\]!()_~|-]")
	slugBadRe = regexp.MustCompile(`[^a-z0-9\p{Han}_-]+`)
)

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugBadRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = fmt.Sprintf("post-%d", os.Getpid())
	}
	return s
}

// buildPost 由 Markdown 源文件生成 Post（不含写库）
func buildPost(src, fallbackSlug string) *Post {
	fm, body := parseFrontMatter(src)

	title := fm.Title
	if title == "" {
		if m := h1Re.FindStringSubmatch(body); m != nil {
			title = strings.TrimSpace(m[1])
			body = strings.Replace(body, m[0], "", 1) // 标题已单独展示，正文去掉首个 H1
		}
	}
	slug := fm.Slug
	if slug == "" {
		slug = fallbackSlug
	}
	slug = sanitizeSlug(slug)
	if title == "" {
		title = slug
	}

	summary := fm.Summary
	if summary == "" {
		for _, para := range strings.Split(body, "\n\n") {
			t := strings.TrimSpace(mdSyntax.ReplaceAllString(para, ""))
			t = strings.Join(strings.Fields(t), " ")
			if len([]rune(t)) > 20 {
				r := []rune(t)
				if len(r) > 120 {
					t = string(r[:120]) + "…"
				}
				summary = t
				break
			}
		}
	}

	cover := fm.Cover
	if cover != "" && !strings.HasPrefix(cover, "http") && !strings.HasPrefix(cover, "/") {
		cover = "/media/" + slug + "/" + strings.TrimPrefix(cover, "./")
	}

	return &Post{
		Slug: slug, Title: title, Summary: summary, Tags: fm.Tags, Cover: cover,
		BodyMD: strings.TrimSpace(body), BodyHTML: renderMarkdown(body, slug),
		Visibility: fm.Visibility, PublishedAt: fm.Date,
	}
}

// ---------- 压缩包导入 ----------

// ImportZip 解析 zip：每个 .md 成为一篇文章，同目录的图片/视频拷入 uploads/<slug>/
func (a *App) ImportZip(data []byte) ([]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("无法读取 zip: %w", err)
	}
	var report []string
	type mdFile struct {
		name string
		body string
	}
	var mds []mdFile
	for _, f := range zr.File {
		name := f.Name
		if strings.HasPrefix(name, "__MACOSX") || strings.HasPrefix(path.Base(name), ".") || f.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(path.Ext(name), ".md") || strings.EqualFold(path.Ext(name), ".markdown") {
			rc, err := f.Open()
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			mds = append(mds, mdFile{name: name, body: string(b)})
		}
	}
	if len(mds) == 0 {
		return nil, fmt.Errorf("压缩包里没有找到 .md 文件")
	}

	for _, m := range mds {
		dir := path.Dir(m.name)
		base := strings.TrimSuffix(path.Base(m.name), path.Ext(m.name))
		fallback := base
		if low := strings.ToLower(base); (low == "index" || low == "readme") && dir != "." {
			fallback = path.Base(dir)
		}
		p := buildPost(m.body, fallback)

		// 拷贝同目录（含子目录）下的资源文件
		copied := 0
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX") {
				continue
			}
			ext := strings.ToLower(path.Ext(f.Name))
			if ext == ".md" || ext == ".markdown" {
				continue
			}
			fdir := path.Dir(f.Name)
			if fdir != dir && !strings.HasPrefix(fdir+"/", dir+"/") && dir != "." {
				continue
			}
			rel := f.Name
			if dir != "." {
				rel = strings.TrimPrefix(f.Name, dir+"/")
			}
			if strings.Contains(rel, "..") {
				continue
			}
			dst := filepath.Join(a.uploads, p.Slug, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			out, err := os.Create(dst)
			if err == nil {
				io.Copy(out, rc)
				out.Close()
				copied++
			}
			rc.Close()
		}

		if err := a.store.UpsertPost(p); err != nil {
			report = append(report, fmt.Sprintf("❌ %s: %v", m.name, err))
			continue
		}
		report = append(report, fmt.Sprintf("✅ 《%s》 → /blog/%s（资源 %d 个）", p.Title, p.Slug, copied))
	}
	return report, nil
}

// ImportMarkdown 导入单个 .md 文件
func (a *App) ImportMarkdown(filename string, data []byte) (string, error) {
	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	p := buildPost(string(data), base)
	if err := a.store.UpsertPost(p); err != nil {
		return "", err
	}
	return fmt.Sprintf("✅ 《%s》 → /blog/%s", p.Title, p.Slug), nil
}
