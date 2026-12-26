package api

import (
	"html/template"
)

type blogRelatedItem struct {
	Title   string
	URL     string
	Excerpt string
}

type blogPageData struct {
	Lang            string
	BaiduPushJS     template.HTML
	Title           string
	SiteName        string
	SiteDescription string
	MetaDescription string
	Canonical       string
	PublishedISO    string
	UpdatedISO      string
	PublishedDate   string
	Author          string
	ReadingMinutes  int
	ContentHTML     template.HTML
	FAQ             []FAQView
	SchemaJS        template.JS
	CTA             string
	CTAURL          string
	Related         []blogRelatedItem
	CurrentYear     int
	CSS             template.CSS
}

// FAQView is a template-friendly FAQ item.
type FAQView struct {
	Q string
	A string
}

const blogCSS = `
:root{--bg:#fff;--surface:#fff;--ink:#0a0d12;--ink-2:#2b3340;--muted:#5b6472;--line:#e6e9ef;--brand:#1d5bff;--brand-ink:#0b3fcc;--brand-soft:#eaf0ff;--nav-bg:#0a0d12;--nav-fg:#f5f7fa;--nav-muted:#8b95a7;--ok:#0a7f4f;--radius:12px}
*{box-sizing:border-box}
html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--bg);color:var(--ink);font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Inter","PingFang SC","Hiragino Sans GB","Microsoft YaHei",system-ui,sans-serif;line-height:1.75;font-size:16px}
a{color:var(--brand-ink);text-decoration:none}
a:hover{text-decoration:underline}
.site-header{background:var(--nav-bg);color:var(--nav-fg)}
.site-header .inner{max-width:820px;margin:0 auto;padding:14px 24px;display:flex;justify-content:space-between;align-items:center;gap:16px}
.site-header a{color:var(--nav-fg);font-weight:600;letter-spacing:.01em}
.site-header nav a{color:var(--nav-muted);font-weight:500;font-size:14px;margin-left:16px}
main{max-width:820px;margin:0 auto;padding:28px 24px 64px}
.breadcrumb{font-size:13px;color:var(--muted);margin-bottom:20px}
.breadcrumb a{color:var(--muted)}
h1{font-size:34px;line-height:1.3;font-weight:600;letter-spacing:-.01em;margin:0 0 14px}
.meta{display:flex;flex-wrap:wrap;gap:8px 18px;font-size:13px;color:var(--muted);padding-bottom:20px;margin-bottom:28px;border-bottom:1px solid var(--line)}
.content h2{font-size:24px;line-height:1.4;font-weight:600;margin:34px 0 12px}
.content h3{font-size:19px;font-weight:600;margin:26px 0 10px}
.content p{margin:0 0 16px}
.content ul,.content ol{margin:0 0 18px;padding-left:22px}
.content li{margin-bottom:6px}
.content table{width:100%;border-collapse:collapse;margin:18px 0;font-size:14px;display:block;overflow-x:auto}
.content th,.content td{border:1px solid var(--line);padding:8px 12px;text-align:left;vertical-align:top}
.content th{background:#f5f7fa;font-weight:600}
.content blockquote{margin:18px 0;padding:10px 16px;border-left:3px solid var(--brand);background:#f5f7fa;color:var(--ink-2)}
.content code{font-family:ui-monospace,"SF Mono","JetBrains Mono",Menlo,monospace;font-size:14px;background:#f5f7fa;padding:1px 5px;border-radius:4px}
.content pre{background:#0a0d12;color:#f5f7fa;padding:14px 16px;border-radius:var(--radius);overflow-x:auto;font-size:14px}
.content pre code{background:transparent;color:inherit;padding:0}
.content img{max-width:100%;height:auto;border-radius:8px}
.faq{margin-top:40px}
.faq h2{font-size:22px;font-weight:600;margin:0 0 14px}
.faq details{border:1px solid var(--line);border-radius:var(--radius);padding:12px 16px;margin-bottom:10px;background:var(--surface)}
.faq summary{cursor:pointer;font-weight:600;list-style:none;display:flex;justify-content:space-between;gap:12px}
.faq summary::-webkit-details-marker{display:none}
.faq summary::after{content:"+";color:var(--brand);font-weight:600}
.faq details[open] summary::after{content:"−"}
.faq details p{margin:10px 0 0;color:var(--ink-2)}
.cta{margin:40px 0 8px;padding:24px;border:1px solid var(--line);border-radius:var(--radius);background:#f5f7fa;display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:14px}
.cta p{margin:0;font-weight:600}
.btn{display:inline-block;background:var(--brand);color:#fff;padding:10px 20px;border-radius:8px;font-weight:600;font-size:15px}
.btn:hover{background:var(--brand-ink);text-decoration:none}
.related{margin-top:44px}
.related h2{font-size:20px;font-weight:600;margin:0 0 14px}
.related-list{display:grid;gap:12px}
.related-item{display:block;border:1px solid var(--line);border-radius:var(--radius);padding:14px 16px;color:var(--ink)}
.related-item:hover{border-color:var(--brand);text-decoration:none}
.related-item strong{display:block;font-weight:600;margin-bottom:4px}
.related-item span{font-size:13px;color:var(--muted)}
.site-footer{border-top:1px solid var(--line);color:var(--muted);font-size:13px}
.site-footer .inner{max-width:820px;margin:0 auto;padding:20px 24px}
@media (max-width:640px){h1{font-size:27px}main{padding:22px 16px 48px}.site-header .inner{padding:12px 16px}.cta{padding:18px}body{font-size:15px}}
`

const blogTemplate = `<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<meta name="description" content="{{.MetaDescription}}">
<link rel="canonical" href="{{.Canonical}}">
<meta property="og:type" content="article">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.MetaDescription}}">
<meta property="og:url" content="{{.Canonical}}">
<meta property="og:site_name" content="{{.SiteName}}">
<meta property="article:published_time" content="{{.PublishedISO}}">
<meta property="article:modified_time" content="{{.UpdatedISO}}">
<meta name="twitter:card" content="summary">
<meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{.MetaDescription}}">
<script type="application/ld+json">{{.SchemaJS}}</script>
{{if .BaiduPushJS}}{{.BaiduPushJS}}{{end}}
<style>{{.CSS}}</style>
</head>
<body>
<header class="site-header">
  <div class="inner">
    <a href="/">{{.SiteName}}</a>
    <nav><a href="/">首页</a><a href="/articles">文章管理</a></nav>
  </div>
</header>
<main>
  <nav class="breadcrumb" aria-label="面包屑"><a href="/">首页</a> / <span>文章</span></nav>
  <article>
    <h1>{{.Title}}</h1>
    <div class="meta">
      <span>作者：{{.Author}}</span>
      <time datetime="{{.PublishedISO}}">{{.PublishedDate}}</time>
      <span>约 {{.ReadingMinutes}} 分钟阅读</span>
    </div>
    <div class="content">{{.ContentHTML}}</div>
    {{if .FAQ}}
    <section class="faq" aria-label="常见问题">
      <h2>常见问题</h2>
      {{range .FAQ}}
      <details>
        <summary>{{.Q}}</summary>
        <p>{{.A}}</p>
      </details>
      {{end}}
    </section>
    {{end}}
    <section class="cta">
      <p>{{.CTA}}</p>
      <a class="btn" href="{{.CTAURL}}">了解更多</a>
    </section>
  </article>
  {{if .Related}}
  <section class="related" aria-label="相关文章">
    <h2>相关文章</h2>
    <div class="related-list">
      {{range .Related}}
      <a class="related-item" href="{{.URL}}">
        <strong>{{.Title}}</strong>
        <span>{{.Excerpt}}</span>
      </a>
      {{end}}
    </div>
  </section>
  {{end}}
</main>
<footer class="site-footer">
  <div class="inner">© {{.CurrentYear}} {{.SiteName}}</div>
</footer>
<script src="/t.js" defer></script>
</body>
</html>
`

const notFoundTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>页面不存在</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0a0d12;color:#f5f7fa;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",system-ui,sans-serif;text-align:center;padding:24px}
.box{max-width:420px}
h1{font-size:64px;line-height:1;margin:0 0 16px;font-weight:600;letter-spacing:-.02em}
p{margin:0 0 10px;color:#8b95a7;font-size:15px}
a{display:inline-block;margin-top:18px;padding:10px 20px;border-radius:8px;background:#1d5bff;color:#fff;text-decoration:none;font-weight:600;font-size:15px}
</style>
</head>
<body>
<div class="box">
  <h1>404</h1>
  <p>页面不存在或链接已失效。</p>
  <p>请检查地址是否正确，或返回首页继续浏览。</p>
  <a href="/">返回首页</a>
</div>
</body>
</html>
`

// baiduPushJSScript 为契约第 6 节指定的百度官方自动推送 JS，仅作为常量注入，不接受用户输入。
const baiduPushJSScript = `<script>
(function(){var bp=document.createElement('script');var curProtocol=window.location.protocol.split(':')[0];
if(curProtocol==='https'){bp.src='https://zz.bdstatic.com/linksubmit/push.js';}
else{bp.src='http://push.zhanzhang.baidu.com/push.js';}
var s=document.getElementsByTagName('script')[0];s.parentNode.insertBefore(bp,s);})();
</script>`

var (
	blogTmpl     = template.Must(template.New("blog").Parse(blogTemplate))
	notFoundTmpl = template.Must(template.New("notfound").Parse(notFoundTemplate))
)
