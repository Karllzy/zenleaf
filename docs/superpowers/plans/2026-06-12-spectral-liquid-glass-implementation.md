# Spectral Liquid Glass Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Upgrade ZenLeaf to the approved spectral liquid glass material with abstract animated light ribbons while preserving readability, accessibility, and the existing architecture.

**Architecture:** Keep the effect CSS-driven. Add two decorative ribbon elements to the existing background container, centralize dark/light material values in CSS custom properties, and map existing content-heavy components to a more opaque reading material without changing application behavior.

**Tech Stack:** Go embedded filesystem tests, Go HTML templates, CSS custom properties, native browser filters and media queries.

---

### Task 1: Add Visual Asset Contract

**Files:**
- Create: `visual_contract_test.go`

- [ ] **Step 1: Write a failing embedded-resource test**

Add a test that reads `web/static/css/main.css` and `web/templates/base.html` from `embeddedWeb`. Assert that the CSS contains the new ribbon selectors, reading material selector, `@supports` fallback, and reduced-motion rule, and that the template contains two decorative ribbon elements.

- [ ] **Step 2: Run the focused test and verify failure**

Run:

```bash
go test ./... -run TestSpectralGlassVisualContract
```

Expected: FAIL because the spectral ribbon and material contract has not been implemented.

### Task 2: Implement Spectral Glass and Background

**Files:**
- Modify: `web/static/css/main.css`
- Modify: `web/templates/base.html`

- [ ] **Step 1: Add background ribbon markup**

Inside the existing `.bg` element, add two decorative `<i>` elements with `ribbon ribbon-one` and `ribbon ribbon-two` classes. Keep the container `aria-hidden="true"`.

- [ ] **Step 2: Replace neutral material tokens with spectral tokens**

Define dark and light theme variables for:

- page background and ambient radial colors
- default, control, and reading glass fills
- spectral border gradient
- blue/pink dispersion colors
- ribbon gradients and shadows

- [ ] **Step 3: Implement animated abstract ribbons**

Add blurred, rotated, low-opacity ribbon shapes behind page content. Use long animation durations and disable animation under `prefers-reduced-motion: reduce`.

- [ ] **Step 4: Implement three material levels**

Use the most transparent material for `.nav` and `.btn`, the default material for ordinary `.glass` cards, and the reading material for `.prose`, forms, tables, search results, and admin content containers.

- [ ] **Step 5: Add rendering fallbacks and mobile cost controls**

Add an `@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px)))` fallback with more opaque fills. Reduce filter radius, ribbon size, and shadow cost below the mobile breakpoint.

- [ ] **Step 6: Run the focused test and verify success**

Run:

```bash
go test ./... -run TestSpectralGlassVisualContract
```

Expected: PASS.

### Task 3: Update Documentation and Verify

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Update the feature description**

Describe the homepage as spectral liquid glass with ambient ribbons, background refraction, pointer highlights, and dark/light themes. Preserve the existing bilingual and poster showcase documentation.

- [ ] **Step 2: Run engineering verification**

Run:

```bash
gofmt -w *.go
go test ./...
go vet ./...
go build ./...
```

Expected: all commands exit successfully.

- [ ] **Step 3: Run the app with temporary data**

Run:

```bash
go run . -addr 127.0.0.1:8000 -data /tmp/zenleaf-agent-data
```

Do not use `zenleaf/data/`.

- [ ] **Step 4: Perform browser verification**

Check:

- homepage in dark and light themes
- homepage at desktop and mobile widths
- blog, article, and search pages
- theme, language, navigation search, and carousel interactions
- no visible overflow and acceptable long-text readability

- [ ] **Step 5: Review the final diff**

Confirm only the intended visual contract test, CSS, base template background markup, and README text were added by this task. Do not revert or restage unrelated user changes.
