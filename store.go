package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

type Store struct {
	db     *sql.DB
	secret []byte
}

const schema = `
CREATE TABLE IF NOT EXISTS settings(
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS posts(
	id INTEGER PRIMARY KEY,
	slug TEXT UNIQUE NOT NULL,
	title TEXT NOT NULL,
	summary TEXT NOT NULL DEFAULT '',
	tags TEXT NOT NULL DEFAULT '',
	cover TEXT NOT NULL DEFAULT '',
	body_md TEXT NOT NULL,
	body_html TEXT NOT NULL,
	visibility TEXT NOT NULL DEFAULT 'public',
	featured INTEGER NOT NULL DEFAULT 0,
	published_at TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL DEFAULT ''
);
CREATE VIRTUAL TABLE IF NOT EXISTS posts_fts USING fts5(
	title, summary, tags, body, tokenize='trigram'
);
CREATE TABLE IF NOT EXISTS page_views(
	id INTEGER PRIMARY KEY,
	path TEXT NOT NULL,
	referrer TEXT NOT NULL DEFAULT '',
	visitor TEXT NOT NULL DEFAULT '',
	day TEXT NOT NULL,
	ts TEXT NOT NULL DEFAULT (datetime('now','localtime'))
);
CREATE INDEX IF NOT EXISTS idx_views_day ON page_views(day);
`

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite 单写者，串行化最稳
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	if err := ensurePostColumns(db); err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.loadSecret(); err != nil {
		return nil, err
	}
	return s, nil
}

func ensurePostColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(posts)`)
	if err != nil {
		return err
	}
	hasFeatured := false
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "featured" {
			hasFeatured = true
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if hasFeatured {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE posts ADD COLUMN featured INTEGER NOT NULL DEFAULT 0`)
	return err
}

// ---------- 设置 / 密钥 / 密码 ----------

func (s *Store) GetSetting(key string) string {
	var v string
	s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	return v
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (s *Store) loadSecret() error {
	hexSecret := s.GetSetting("secret")
	if hexSecret == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		hexSecret = hex.EncodeToString(b)
		if err := s.SetSetting("secret", hexSecret); err != nil {
			return err
		}
	}
	b, err := hex.DecodeString(hexSecret)
	if err != nil {
		return err
	}
	s.secret = b
	return nil
}

// EnsureAdminPassword 首次运行生成随机密码并返回明文，否则返回 ""
func (s *Store) EnsureAdminPassword() (string, error) {
	if s.GetSetting("admin_hash") != "" {
		return "", nil
	}
	raw := make([]byte, 9)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	pw := hex.EncodeToString(raw) // 18 位十六进制
	if err := s.SetAdminPassword(pw); err != nil {
		return "", err
	}
	return pw, nil
}

func (s *Store) SetAdminPassword(pw string) error {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.SetSetting("admin_hash", string(h))
}

func (s *Store) CheckAdminPassword(pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(s.GetSetting("admin_hash")), []byte(pw)) == nil
}

// Sign 用站点密钥做 HMAC，用于会话 cookie
func (s *Store) Sign(msg string) string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// ---------- 文章 ----------

type Post struct {
	ID          int64
	Slug        string
	Title       string
	Summary     string
	Tags        string
	Cover       string
	BodyMD      string
	BodyHTML    string
	Visibility  string // public | unlisted | private
	Featured    bool
	PublishedAt string
	UpdatedAt   string
}

func (p *Post) TagList() []string {
	var out []string
	for _, t := range strings.Split(p.Tags, ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

const postCols = `id, slug, title, summary, tags, cover, body_md, body_html, visibility, featured, published_at, updated_at`
const postColsAliased = `p.id, p.slug, p.title, p.summary, p.tags, p.cover, p.body_md, p.body_html, p.visibility, p.featured, p.published_at, p.updated_at`

func scanPost(row interface{ Scan(...any) error }) (*Post, error) {
	p := &Post{}
	err := row.Scan(&p.ID, &p.Slug, &p.Title, &p.Summary, &p.Tags, &p.Cover,
		&p.BodyMD, &p.BodyHTML, &p.Visibility, &p.Featured, &p.PublishedAt, &p.UpdatedAt)
	return p, err
}

func (s *Store) CountPosts() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM posts`).Scan(&n)
	return n, err
}

// UpsertPost 以 slug 为唯一键插入或更新，并同步全文索引
func (s *Store) UpsertPost(p *Post) error {
	if p.Visibility == "" {
		p.Visibility = "public"
	}
	if p.PublishedAt == "" {
		p.PublishedAt = time.Now().Format("2006-01-02")
	}
	p.UpdatedAt = time.Now().Format("2006-01-02 15:04")
	_, err := s.db.Exec(`INSERT INTO posts(slug,title,summary,tags,cover,body_md,body_html,visibility,published_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(slug) DO UPDATE SET title=excluded.title, summary=excluded.summary, tags=excluded.tags,
			cover=excluded.cover, body_md=excluded.body_md, body_html=excluded.body_html,
			visibility=excluded.visibility, published_at=excluded.published_at, updated_at=excluded.updated_at`,
		p.Slug, p.Title, p.Summary, p.Tags, p.Cover, p.BodyMD, p.BodyHTML, p.Visibility, p.PublishedAt, p.UpdatedAt)
	if err != nil {
		return err
	}
	// 更新路径下 LastInsertId 不可靠，统一按 slug 取回 id
	if err := s.db.QueryRow(`SELECT id FROM posts WHERE slug=?`, p.Slug).Scan(&p.ID); err != nil {
		return err
	}
	s.db.Exec(`DELETE FROM posts_fts WHERE rowid=?`, p.ID)
	_, err = s.db.Exec(`INSERT INTO posts_fts(rowid,title,summary,tags,body) VALUES(?,?,?,?,?)`,
		p.ID, p.Title, p.Summary, p.Tags, stripHTML(p.BodyHTML))
	return err
}

// ReindexFTS 重建全文索引（启动时调用，自愈历史不一致）
func (s *Store) ReindexFTS() error {
	if _, err := s.db.Exec(`DELETE FROM posts_fts`); err != nil {
		return err
	}
	rows, err := s.db.Query(`SELECT id, title, summary, tags, body_html FROM posts`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type rec struct {
		id                         int64
		title, summary, tags, body string
	}
	var recs []rec
	for rows.Next() {
		var r rec
		if err := rows.Scan(&r.id, &r.title, &r.summary, &r.tags, &r.body); err != nil {
			return err
		}
		recs = append(recs, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range recs {
		if _, err := s.db.Exec(`INSERT INTO posts_fts(rowid,title,summary,tags,body) VALUES(?,?,?,?,?)`,
			r.id, r.title, r.summary, r.tags, stripHTML(r.body)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetPost(slug string) (*Post, error) {
	return scanPost(s.db.QueryRow(`SELECT `+postCols+` FROM posts WHERE slug=?`, slug))
}

func (s *Store) GetPostByID(id int64) (*Post, error) {
	return scanPost(s.db.QueryRow(`SELECT `+postCols+` FROM posts WHERE id=?`, id))
}

// ListPosts 列出文章；includePrivate=false 时仅 public
func (s *Store) ListPosts(includePrivate bool, tag string, limit int) ([]*Post, error) {
	q := `SELECT ` + postCols + ` FROM posts WHERE 1=1`
	var args []any
	if !includePrivate {
		q += ` AND visibility='public'`
	}
	if tag != "" {
		q += ` AND (','||REPLACE(tags,' ','')||',') LIKE ?`
		args = append(args, "%,"+strings.ReplaceAll(tag, " ", "")+",%")
	}
	q += ` ORDER BY published_at DESC, id DESC`
	if limit > 0 {
		q += fmt.Sprintf(` LIMIT %d`, limit)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListFeaturedPosts 优先返回后台手动精选的文章，其余按浏览量和发布时间补足。
func (s *Store) ListFeaturedPosts(limit int) ([]*Post, error) {
	q := `SELECT ` + postColsAliased + `
		FROM posts p
		LEFT JOIN (
			SELECT substr(path, 7) AS slug, COUNT(*) AS views
			FROM page_views
			WHERE path LIKE '/blog/%'
			GROUP BY path
		) v ON v.slug = p.slug
		WHERE p.visibility='public'
		ORDER BY p.featured DESC, COALESCE(v.views, 0) DESC, p.published_at DESC, p.id DESC`
	if limit > 0 {
		q += fmt.Sprintf(` LIMIT %d`, limit)
	}
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeletePost(id int64) error {
	s.db.Exec(`DELETE FROM posts_fts WHERE rowid=?`, id)
	_, err := s.db.Exec(`DELETE FROM posts WHERE id=?`, id)
	return err
}

func (s *Store) SetVisibility(id int64, v string) error {
	_, err := s.db.Exec(`UPDATE posts SET visibility=? WHERE id=?`, v, id)
	return err
}

func (s *Store) SetFeatured(id int64, featured bool) error {
	_, err := s.db.Exec(`UPDATE posts SET featured=? WHERE id=?`, featured, id)
	return err
}

// SearchPosts 全文搜索：≥3 字用 FTS5 trigram，短查询回退 LIKE
func (s *Store) SearchPosts(query string, includePrivate bool) ([]*Post, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	vis := ` AND p.visibility='public'`
	if includePrivate {
		vis = ``
	}
	var rows *sql.Rows
	var err error
	if len([]rune(query)) >= 3 {
		ftsQ := `"` + strings.ReplaceAll(query, `"`, `""`) + `"`
		rows, err = s.db.Query(`SELECT `+colsWithPrefix("p")+` FROM posts_fts f
			JOIN posts p ON p.id=f.rowid
			WHERE posts_fts MATCH ?`+vis+` ORDER BY rank LIMIT 30`, ftsQ)
	} else {
		like := "%" + query + "%"
		rows, err = s.db.Query(`SELECT `+colsWithPrefix("p")+` FROM posts p
			WHERE (p.title LIKE ? OR p.summary LIKE ? OR p.tags LIKE ? OR p.body_md LIKE ?)`+vis+`
			ORDER BY p.published_at DESC LIMIT 30`, like, like, like, like)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func colsWithPrefix(t string) string {
	parts := strings.Split(postCols, ", ")
	for i := range parts {
		parts[i] = t + "." + parts[i]
	}
	return strings.Join(parts, ", ")
}

// ---------- 流量统计 ----------

// TrackView 记录一次页面访问；visitor 为按天轮换的匿名指纹
func (s *Store) TrackView(path, referrer, ip, ua string) {
	day := time.Now().Format("2006-01-02")
	visitor := s.Sign(day + "|" + ip + "|" + ua)[:16]
	s.db.Exec(`INSERT INTO page_views(path,referrer,visitor,day) VALUES(?,?,?,?)`,
		path, referrer, visitor, day)
}

type DayStat struct {
	Day     string
	Views   int
	Uniques int
}

func (s *Store) DailyStats(days int) ([]DayStat, error) {
	rows, err := s.db.Query(`SELECT day, COUNT(*), COUNT(DISTINCT visitor) FROM page_views
		WHERE day >= date('now','localtime', ?) GROUP BY day ORDER BY day`,
		fmt.Sprintf("-%d days", days-1))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byDay := map[string]DayStat{}
	for rows.Next() {
		var d DayStat
		if err := rows.Scan(&d.Day, &d.Views, &d.Uniques); err != nil {
			return nil, err
		}
		byDay[d.Day] = d
	}
	// 补齐没有访问的日期，保证图表连续
	var out []DayStat
	for i := days - 1; i >= 0; i-- {
		day := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		if d, ok := byDay[day]; ok {
			out = append(out, d)
		} else {
			out = append(out, DayStat{Day: day})
		}
	}
	return out, rows.Err()
}

type PathStat struct {
	Path  string
	Count int
}

func (s *Store) TopPaths(days, limit int) ([]PathStat, error) {
	return s.pathStats(`SELECT path, COUNT(*) c FROM page_views
		WHERE day >= date('now','localtime', ?) GROUP BY path ORDER BY c DESC LIMIT ?`, days, limit)
}

func (s *Store) TopReferrers(days, limit int) ([]PathStat, error) {
	return s.pathStats(`SELECT referrer, COUNT(*) c FROM page_views
		WHERE day >= date('now','localtime', ?) AND referrer != '' GROUP BY referrer ORDER BY c DESC LIMIT ?`, days, limit)
}

func (s *Store) pathStats(q string, days, limit int) ([]PathStat, error) {
	rows, err := s.db.Query(q, fmt.Sprintf("-%d days", days-1), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PathStat
	for rows.Next() {
		var p PathStat
		if err := rows.Scan(&p.Path, &p.Count); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// TodayStats 返回今日 PV/UV 与累计 PV
func (s *Store) TodayStats() (views, uniques, total int) {
	day := time.Now().Format("2006-01-02")
	s.db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT visitor) FROM page_views WHERE day=?`, day).Scan(&views, &uniques)
	s.db.QueryRow(`SELECT COUNT(*) FROM page_views`).Scan(&total)
	return
}
