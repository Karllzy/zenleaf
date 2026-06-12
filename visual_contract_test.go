package main

import (
	"strings"
	"testing"
)

func TestSpectralGlassVisualContract(t *testing.T) {
	cssBytes, err := embeddedWeb.ReadFile("web/static/css/main.css")
	if err != nil {
		t.Fatalf("read embedded stylesheet: %v", err)
	}
	templateBytes, err := embeddedWeb.ReadFile("web/templates/base.html")
	if err != nil {
		t.Fatalf("read embedded base template: %v", err)
	}

	css := string(cssBytes)
	template := string(templateBytes)

	cssRequirements := []string{
		"--glass-reading:",
		"--ribbon-one:",
		".ribbon-one",
		".glass-reading",
		"@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px)))",
		".ribbon { animation: none;",
	}
	for _, requirement := range cssRequirements {
		if !strings.Contains(css, requirement) {
			t.Errorf("stylesheet missing spectral glass contract %q", requirement)
		}
	}

	templateRequirements := []string{
		`class="ribbon ribbon-one"`,
		`class="ribbon ribbon-two"`,
		`/static/css/main.css?v=20260612-2`,
		`/static/js/main.js?v=20260612-2`,
	}
	for _, requirement := range templateRequirements {
		if !strings.Contains(template, requirement) {
			t.Errorf("base template missing spectral background element %q", requirement)
		}
	}
}

func TestHomepageMilestonesAndContactContract(t *testing.T) {
	templateBytes, err := embeddedWeb.ReadFile("web/templates/index.html")
	if err != nil {
		t.Fatalf("read embedded homepage template: %v", err)
	}

	template := string(templateBytes)
	requirements := []string{
		`class="milestone-grid"`,
		`南京林业大学机械工程博士`,
		`加拿大阿尔伯塔大学联合培养博士`,
		`学习强国专题报道`,
		`牛！这群大学生发明出擅长写古诗的机器人`,
		`https://article.xuexi.cn/articles/index.html?art_id=8224190054829317057`,
		`https://app.myzaker.com/news/article.php?pk=5ac362b81bc8e05b100002ce`,
		`mailto:lizhenye5308@163.com`,
	}
	for _, requirement := range requirements {
		if !strings.Contains(template, requirement) {
			t.Errorf("homepage missing milestone or contact contract %q", requirement)
		}
	}
}
