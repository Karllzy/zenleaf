/* ZenLeaf 前端交互：主题切换 / 滚动浮现 / 数字滚动 / 玻璃高光 / 即时搜索 / 拖拽上传 */
(() => {
  // ---------- 主题 ----------
  const root = document.documentElement;
  const saved = localStorage.getItem("theme");
  if (saved) root.dataset.theme = saved;
  else if (matchMedia("(prefers-color-scheme: light)").matches) root.dataset.theme = "light";
  document.getElementById("themeToggle")?.addEventListener("click", () => {
    const next = root.dataset.theme === "light" ? "dark" : "light";
    root.dataset.theme = next;
    localStorage.setItem("theme", next);
  });

  // ---------- 中英双语 ----------
  let currentLang = root.dataset.lang === "en" ? "en" : "zh";
  const text = (zh, en) => currentLang === "en" ? en : zh;
  const applyLanguage = (lang) => {
    currentLang = lang === "en" ? "en" : "zh";
    root.dataset.lang = currentLang;
    root.lang = currentLang === "en" ? "en" : "zh-CN";
    localStorage.setItem("lang", currentLang);
    document.querySelectorAll("[data-placeholder-zh]").forEach((el) => {
      el.placeholder = currentLang === "en" ? el.dataset.placeholderEn : el.dataset.placeholderZh;
    });
    const btn = document.getElementById("langToggle");
    if (btn) {
      const toEnglish = currentLang === "zh";
      btn.textContent = toEnglish ? "EN" : "中";
      btn.title = toEnglish ? "English" : "中文";
      btn.setAttribute("aria-label", toEnglish ? "Switch to English" : "切换到中文");
    }
  };
  applyLanguage(currentLang);
  document.getElementById("langToggle")?.addEventListener("click", () => {
    applyLanguage(currentLang === "zh" ? "en" : "zh");
  });

  // ---------- 滚动浮现 ----------
  const io = new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (e.isIntersecting) { e.target.classList.add("in"); io.unobserve(e.target); }
    }
  }, { threshold: 0.12 });
  document.querySelectorAll(".reveal:not(.in)").forEach(el => io.observe(el));

  // ---------- 数字滚动 ----------
  const animateCount = (el) => {
    const target = +el.dataset.n;
    const dur = 1400, t0 = performance.now();
    const tick = (t) => {
      const p = Math.min((t - t0) / dur, 1);
      el.textContent = Math.round(target * (1 - Math.pow(1 - p, 3)));
      if (p < 1) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  };
  const cio = new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (e.isIntersecting) { animateCount(e.target); cio.unobserve(e.target); }
    }
  }, { threshold: 0.5 });
  document.querySelectorAll(".count").forEach(el => cio.observe(el));

  // ---------- 玻璃卡片鼠标高光 ----------
  document.addEventListener("pointermove", (e) => {
    const el = e.target.closest?.(".glass");
    if (!el) return;
    const r = el.getBoundingClientRect();
    el.style.setProperty("--mx", ((e.clientX - r.left) / r.width * 100) + "%");
    el.style.setProperty("--my", ((e.clientY - r.top) / r.height * 100) + "%");
  }, { passive: true });

  // ---------- 首页工作海报 ----------
  document.querySelectorAll("[data-carousel]").forEach((carousel) => {
    const tabs = [...carousel.querySelectorAll("[data-carousel-tab]")];
    const panels = [...carousel.querySelectorAll("[data-carousel-panel]")];
    const dots = carousel.querySelector("[data-carousel-dots]");
    const current = carousel.querySelector("[data-carousel-current]");
    const total = carousel.querySelector("[data-carousel-total]");
    const prev = carousel.querySelector("[data-carousel-prev]");
    const next = carousel.querySelector("[data-carousel-next]");
    let panel = panels.find((el) => !el.hidden) || panels[0];
    let index = 0;
    let scrollFrame;
    let dragStartX = 0;
    let dragStartScroll = 0;
    let dragging = false;
    let didDrag = false;

    const slides = () => [...panel.querySelectorAll("[data-carousel-slide]")];
    const clampIndex = (value) => Math.max(0, Math.min(value, slides().length - 1));
    const updateUI = () => {
      const items = slides();
      index = clampIndex(index);
      items.forEach((item, i) => item.classList.toggle("active", i === index));
      if (current) current.textContent = String(index + 1).padStart(2, "0");
      if (total) total.textContent = String(items.length).padStart(2, "0");
      dots?.querySelectorAll("button").forEach((dot, i) => {
        dot.classList.toggle("active", i === index);
        dot.setAttribute("aria-current", i === index ? "true" : "false");
      });
    };
    const scrollToIndex = (value, behavior = "smooth") => {
      const items = slides();
      if (!items.length) return;
      index = clampIndex(value);
      const item = items[index];
      const left = item.offsetLeft - (panel.clientWidth - item.clientWidth) / 2;
      panel.scrollTo({ left, behavior });
      updateUI();
    };
    const rebuildDots = () => {
      if (!dots) return;
      dots.innerHTML = "";
      slides().forEach((_, i) => {
        const dot = document.createElement("button");
        dot.type = "button";
        dot.setAttribute("aria-label", `${text("第", "Poster ")} ${i + 1}`);
        dot.addEventListener("click", () => scrollToIndex(i));
        dots.appendChild(dot);
      });
      updateUI();
    };
    const nearestSlide = () => {
      const items = slides();
      if (!items.length) return;
      if (panel.scrollLeft <= 2) {
        index = 0;
        updateUI();
        return;
      }
      if (panel.scrollLeft >= panel.scrollWidth - panel.clientWidth - 2) {
        index = items.length - 1;
        updateUI();
        return;
      }
      const center = panel.scrollLeft + panel.clientWidth / 2;
      let nearest = 0;
      let distance = Infinity;
      items.forEach((item, i) => {
        const itemCenter = item.offsetLeft + item.clientWidth / 2;
        const nextDistance = Math.abs(itemCenter - center);
        if (nextDistance < distance) {
          distance = nextDistance;
          nearest = i;
        }
      });
      index = nearest;
      updateUI();
    };
    const activatePanel = (name) => {
      tabs.forEach((tab) => {
        const active = tab.dataset.carouselTab === name;
        tab.classList.toggle("active", active);
        tab.setAttribute("aria-selected", String(active));
      });
      panels.forEach((candidate) => {
        const active = candidate.dataset.carouselPanel === name;
        candidate.hidden = !active;
        candidate.classList.toggle("active", active);
        if (active) panel = candidate;
      });
      index = 0;
      panel.scrollLeft = 0;
      rebuildDots();
    };

    tabs.forEach((tab) => tab.addEventListener("click", () => activatePanel(tab.dataset.carouselTab)));
    prev?.addEventListener("click", () => scrollToIndex(index - 1));
    next?.addEventListener("click", () => scrollToIndex(index + 1));
    carousel.tabIndex = 0;
    carousel.addEventListener("keydown", (e) => {
      if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
      e.preventDefault();
      scrollToIndex(index + (e.key === "ArrowRight" ? 1 : -1));
    });
    panels.forEach((candidate) => {
      candidate.addEventListener("scroll", () => {
        if (candidate !== panel || dragging) return;
        cancelAnimationFrame(scrollFrame);
        scrollFrame = requestAnimationFrame(nearestSlide);
      }, { passive: true });
      candidate.addEventListener("pointerdown", (e) => {
        if (e.pointerType === "touch" || e.button !== 0) return;
        dragging = true;
        didDrag = false;
        dragStartX = e.clientX;
        dragStartScroll = candidate.scrollLeft;
        candidate.classList.add("dragging");
        candidate.setPointerCapture(e.pointerId);
      });
      candidate.addEventListener("pointermove", (e) => {
        if (!dragging || candidate !== panel) return;
        const delta = e.clientX - dragStartX;
        if (Math.abs(delta) > 5) didDrag = true;
        candidate.scrollLeft = dragStartScroll - delta;
      });
      const finishDrag = (e) => {
        if (!dragging) return;
        dragging = false;
        candidate.classList.remove("dragging");
        if (candidate.hasPointerCapture(e.pointerId)) candidate.releasePointerCapture(e.pointerId);
        nearestSlide();
        scrollToIndex(index);
        setTimeout(() => { didDrag = false; }, 0);
      };
      candidate.addEventListener("pointerup", finishDrag);
      candidate.addEventListener("pointercancel", finishDrag);
    });
    carousel.addEventListener("click", (e) => {
      if (didDrag) {
        e.preventDefault();
        e.stopPropagation();
      }
    }, true);
    addEventListener("resize", () => scrollToIndex(index, "auto"), { passive: true });
    rebuildDots();
  });

  // ---------- 导航栏搜索（玻璃条变形为搜索框） ----------
  const nav = document.getElementById("nav");
  const searchBtn = document.getElementById("searchBtn");
  const navInput = document.getElementById("navSearchInput");
  const navResults = document.getElementById("navResults");
  if (nav && searchBtn && navInput && navResults) {
    const escHtml = (s) => s.replace(/[&<>"]/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
    let timer, ctrl, sel = -1;
    const close = () => {
      nav.classList.remove("searching");
      navResults.hidden = true;
      navResults.innerHTML = "";
      navInput.value = "";
      sel = -1;
    };
    searchBtn.addEventListener("click", () => {
      if (nav.classList.contains("searching")) { close(); return; }
      nav.classList.add("searching");
      navInput.focus();
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") close();
      if (e.key === "/" && !nav.classList.contains("searching") &&
          !/INPUT|TEXTAREA|SELECT/.test(document.activeElement?.tagName)) {
        e.preventDefault();
        nav.classList.add("searching");
        navInput.focus();
      }
    });
    navInput.addEventListener("keydown", (e) => {
      const items = [...navResults.querySelectorAll("a")];
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        if (!items.length) return;
        sel = (sel + (e.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
        items.forEach((a, i) => a.classList.toggle("sel", i === sel));
      } else if (e.key === "Enter" && sel >= 0 && items[sel]) {
        e.preventDefault();
        location.href = items[sel].href;
      }
    });
    navInput.addEventListener("input", () => {
      clearTimeout(timer);
      sel = -1;
      timer = setTimeout(async () => {
        const q = navInput.value.trim();
        if (!q) { navResults.hidden = true; navResults.innerHTML = ""; return; }
        ctrl?.abort();
        ctrl = new AbortController();
        try {
          const res = await fetch("/api/search?q=" + encodeURIComponent(q), { signal: ctrl.signal });
          const items = await res.json();
          navResults.innerHTML = items.length
            ? items.slice(0, 8).map(p => `
              <a href="/blog/${encodeURIComponent(p.Slug)}"><b>${escHtml(p.Title)}</b><p>${escHtml(p.Summary)}</p></a>`).join("")
            : `<div class="empty">${text(`没有找到「${escHtml(q)}」相关的内容`, `No results for “${escHtml(q)}”`)}</div>`;
          navResults.hidden = false;
        } catch { /* 已被新输入取消 */ }
      }, 180);
    });
  }

  // ---------- 搜索页即时搜索（无 JS 时仍可表单提交） ----------
  const input = document.getElementById("searchInput");
  const box = document.getElementById("searchResults");
  if (input && box) {
    let timer, ctrl;
    const esc = (s) => s.replace(/[&<>"]/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
    input.addEventListener("input", () => {
      clearTimeout(timer);
      timer = setTimeout(async () => {
        const q = input.value.trim();
        if (!q) { box.innerHTML = ""; return; }
        ctrl?.abort();
        ctrl = new AbortController();
        try {
          const res = await fetch("/api/search?q=" + encodeURIComponent(q), { signal: ctrl.signal });
          const items = await res.json();
          box.innerHTML = items.length
            ? items.map(p => `
              <a class="glass result reveal in" href="/blog/${encodeURIComponent(p.Slug)}">
                <h3>${esc(p.Title)}</h3><p>${esc(p.Summary)}</p><time>${esc(p.Date)}</time>
              </a>`).join("")
            : `<div class="glass card center reveal in"><p class="dim">${text(`没有找到「${esc(q)}」相关的内容。`, `No results for “${esc(q)}”.`)}</p></div>`;
        } catch { /* 输入过快被取消，忽略 */ }
      }, 200);
    });
  }

  // ---------- 拖拽上传 ----------
  const dz = document.getElementById("dropzone");
  if (dz) {
    const fileInput = dz.querySelector("input[type=file]");
    const list = document.getElementById("filelist");
    const show = () => {
      list.textContent = [...fileInput.files].map(f => `· ${f.name} (${(f.size / 1024 / 1024).toFixed(1)} MB)`).join("　");
    };
    fileInput.addEventListener("change", show);
    ["dragover", "dragenter"].forEach(ev => dz.addEventListener(ev, e => { e.preventDefault(); dz.classList.add("over"); }));
    ["dragleave", "drop"].forEach(ev => dz.addEventListener(ev, e => { e.preventDefault(); dz.classList.remove("over"); }));
    dz.addEventListener("drop", e => { fileInput.files = e.dataTransfer.files; show(); });
  }
})();
