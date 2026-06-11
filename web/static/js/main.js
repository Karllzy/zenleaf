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
            : `<div class="empty">没有找到「${escHtml(q)}」相关的内容</div>`;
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
            : `<div class="glass card center reveal in"><p class="dim">没有找到「${esc(q)}」相关的内容。</p></div>`;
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
