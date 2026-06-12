# ZenLeaf

个人主页 + 博客 + 私人 Dashboard，单个 Go 二进制，零外部依赖（数据库用内嵌 SQLite）。

## 功能

- **光谱液态玻璃主页**：抽象环境光带、背景折射、分层玻璃材质、滚动浮现、鼠标高光与深浅双主题
- **中英双语界面**：首页和公共导航可即时切换，语言选择保存在浏览器本地
- **海报式工作展示**：代表工作与近期工作分组切换，每组最多展示 3 篇；支持横向拖动、键盘与按钮切换
- **Markdown 一键发布**：后台上传 `.zip`（Markdown + 图片/视频打包）或单个 `.md`，自动建文并修正资源路径；重复上传同名 slug 即覆盖更新
- **全文搜索**：SQLite FTS5（trigram，中文友好），`/search` 页面即时搜索
- **流量统计**：匿名访客指纹（按天轮换，不存原始 IP），近 30 天趋势 / 热门页面 / 来源
- **三档可见性**：`public` 公开 / `unlisted` 不列出 / `private` 仅登录可见 —— 私密文章 + `/dash` 面板即为"仅自己可见"的业务区
- **在线编辑**：后台直接改 Markdown，无需重新上传

## 快速开始

```bash
go build -o zenleaf .
./zenleaf -addr 127.0.0.1:8000 -data data
```

首次启动会在终端打印随机生成的管理员密码，登录 `/admin` 后在「设置」里修改。

- 运行目录下存在 `web/` 时为**开发模式**：模板和 CSS 改完刷新即生效
- 部署时只需拷贝二进制（`web/` 已编译进去）+ `data/` 目录

## Markdown 压缩包格式

zip 内每个 `.md` 成为一篇文章，同目录的图片/视频自动上传。可选 front matter：

```markdown
---
title: 文章标题
date: 2026-06-11
tags: 深度学习, 折腾
summary: 一句话摘要
visibility: public   # public / unlisted / private
cover: cover.jpg
---

正文里直接写 ![图](img.png) 或 <video src="demo.mp4" controls></video>
```

## 部署（Linux + Nginx 示例）

```bash
GOOS=linux GOARCH=amd64 go build -o zenleaf .
```

systemd 服务：

```ini
[Unit]
Description=ZenLeaf
After=network.target

[Service]
WorkingDirectory=/opt/zenleaf
ExecStart=/opt/zenleaf/zenleaf -addr 127.0.0.1:8000 -data /opt/zenleaf/data
Restart=always

[Install]
WantedBy=multi-user.target
```

Nginx 反代（配合 Cloudflare 时记得透传 `X-Forwarded-For`，流量统计依赖它）：

```nginx
server {
    server_name zenleaf.top;
    client_max_body_size 512m;   # 上传视频需要
    location / {
        proxy_pass http://127.0.0.1:8000;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header Host $host;
    }
}
```

## 主页内容维护

主页的个人简介、论文、学术指标及中英文文案都在 `web/templates/index.html` 里直接改（顶部有注释标记），改完刷新即可（开发模式）或重新编译（部署模式）。文章可在后台编辑页勾选“设为代表工作”；没有手动精选时，首页会按公开文章浏览量自动排序。首页每组只取少量文章，以双海报画廊呈现，避免退化成长文章列表。
