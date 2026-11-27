package parse

import "testing"

func TestRefineTitle_StripsDescriptionAndSiteSuffix(t *testing.T) {
	html := `<html><head>` +
		`<title>Article title 前言 性能优化，一个掣肘用户体验的关键模块 - 掘金</title>` +
		`<meta name="description" content="前言 性能优化，一个掣肘用户体验的关键模块。但是我们从整个项目的开发部署过程中总结规范。">` +
		`</head><body><h1>Article title</h1></body></html>`
	got := refineTitle(html, "Article title 前言 性能优化，一个掣肘用户体验的关键模块 - 掘金")
	if got != "Article title" {
		t.Fatalf("refineTitle = %q", got)
	}
}

func TestRefineTitle_SiteNameInOGTitle(t *testing.T) {
	html := `<html><head>` +
		`<title>jev 兼容</title>` +
		`<meta property="og:title" content="鸟窝">` +
		`</head><body><h1>🪹鸟窝</h1><h1>jev 兼容</h1></body></html>`
	got := refineTitle(html, "鸟窝")
	if got != "jev 兼容" {
		t.Fatalf("refineTitle = %q", got)
	}
}

func TestRefineTitle_StripsOGSiteNameSuffix(t *testing.T) {
	html := `<html><head>` +
		`<title>New BigQuery SQL capabilities on tap | Google Cloud Blog</title>` +
		`<meta property="og:site_name" content="Google Cloud Blog">` +
		`</head><body><h1>BigQuery user-friendly SQL</h1></body></html>`
	got := refineTitle(html, "New BigQuery SQL capabilities on tap | Google Cloud Blog")
	if got != "New BigQuery SQL capabilities on tap" {
		t.Fatalf("refineTitle = %q", got)
	}
}

func TestRefineTitle_KeepsGenericHeadingPrefix(t *testing.T) {
	html := `<html><head><title>Introduction to Kubernetes - Blog</title></head>` +
		`<body><h1>Introduction</h1></body></html>`
	got := refineTitle(html, "Introduction to Kubernetes - Blog")
	if got != "Introduction to Kubernetes - Blog" {
		t.Fatalf("refineTitle = %q", got)
	}
}

func TestRefineTitle_KeepsCleanTitle(t *testing.T) {
	html := `<html><head><title>Article title - Blog</title><meta property="og:title" content="Article title"></head>` +
		`<body><h1>Article title</h1></body></html>`
	got := refineTitle(html, "Article title")
	if got != "Article title" {
		t.Fatalf("refineTitle = %q", got)
	}
}
