// 给讲义里的代码块加上语法高亮和「复制」按钮。纯静态、零依赖。
(function () {
  "use strict";

  var GO_TYPES = ["string", "int", "int64", "int32", "float32", "float64", "bool", "byte", "rune", "error", "any"];

  function escapeHTML(s) {
    return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }

  function token(cls, text) {
    return '<span class="tok-' + cls + '">' + escapeHTML(text) + "</span>";
  }

  // 根据代码内容粗略判断语言；目录树 / 流程图不做高亮。
  function detectLang(text) {
    if (text.indexOf("├──") !== -1 || text.indexOf("▼") !== -1 || text.indexOf("│") !== -1) {
      return "text";
    }
    var t = text.trim();
    if (/^[A-Z][A-Z0-9_]*=/.test(t)) return "dotenv";
    if (
      /\bfunc\s+\w+\s*\(/.test(text) ||
      /:=/.test(text) ||
      /\bschema\.[A-Z]\w*/.test(text) ||
      /\bpackage\s+main\b/.test(text) ||
      /\btype\s+\w+\s+struct\b/.test(text)
    ) {
      return "go";
    }
    if (/^[\{\[]/.test(t) && /"[^"]+"\s*:/.test(t)) return "json";
    if (/(^|\n)\s*(#|\$|cd |go |curl |open |export )/.test(t)) return "bash";
    return "text";
  }

  function highlightGo(src) {
    var re = /(\/\/[^\n]*|\/\*[\s\S]*?\*\/)|("(?:\\.|[^"\\\n])*"|`[^`]*`|'(?:\\.|[^'\\\n])*')|(\b(?:package|import|func|return|if|else|for|range|switch|case|default|var|const|type|struct|interface|map|chan|go|defer|select|break|continue|fallthrough|goto)\b)|(\b(?:nil|true|false|iota)\b)|(\b\d+(?:\.\d+)?\b)|([A-Za-z_][A-Za-z0-9_]*)(?=\s*\()|([A-Za-z_][A-Za-z0-9_]*)/g;
    var out = "";
    var last = 0;
    var m;
    while ((m = re.exec(src)) !== null) {
      if (m.index > last) out += escapeHTML(src.slice(last, m.index));
      if (m[1]) {
        out += token("com", m[1]);
      } else if (m[2]) {
        out += token("str", m[2]);
      } else if (m[3]) {
        out += token("kw", m[3]);
      } else if (m[4]) {
        out += token("lit", m[4]);
      } else if (m[5]) {
        out += token("num", m[5]);
      } else if (m[6]) {
        out += token("fn", m[6]);
      } else if (m[7]) {
        var w = m[7];
        if (GO_TYPES.indexOf(w) !== -1 || /^[A-Z]/.test(w)) {
          out += token("type", w);
        } else {
          out += escapeHTML(w);
        }
      }
      last = re.lastIndex;
    }
    if (last < src.length) out += escapeHTML(src.slice(last));
    return out;
  }

  function highlightBash(src) {
    var re = /(#[^\n]*)|("(?:\\.|[^"\\])*"|'[^']*')|(\b(?:cd|go|curl|open|export|run|test|mod|tidy|build|exec)\b)|(\$[A-Za-z_][A-Za-z0-9_]*)|(\B--?[A-Za-z][A-Za-z0-9-]*)/g;
    var out = "";
    var last = 0;
    var m;
    while ((m = re.exec(src)) !== null) {
      if (m.index > last) out += escapeHTML(src.slice(last, m.index));
      if (m[1]) out += token("com", m[1]);
      else if (m[2]) out += token("str", m[2]);
      else if (m[3]) out += token("kw", m[3]);
      else if (m[4]) out += token("var", m[4]);
      else if (m[5]) out += token("flag", m[5]);
      last = re.lastIndex;
    }
    if (last < src.length) out += escapeHTML(src.slice(last));
    return out;
  }

  function highlightJSON(src) {
    var re = /("(?:\\.|[^"\\])*")(\s*:)?|(\b-?\d+(?:\.\d+)?\b)|(\b(?:true|false|null)\b)/g;
    var out = "";
    var last = 0;
    var m;
    while ((m = re.exec(src)) !== null) {
      if (m.index > last) out += escapeHTML(src.slice(last, m.index));
      if (m[1]) {
        if (m[2]) {
          out += token("key", m[1]) + escapeHTML(m[2]);
        } else {
          out += token("str", m[1]);
        }
      } else if (m[3]) {
        out += token("num", m[3]);
      } else if (m[4]) {
        out += token("lit", m[4]);
      }
      last = re.lastIndex;
    }
    if (last < src.length) out += escapeHTML(src.slice(last));
    return out;
  }

  function highlightDotenv(src) {
    return src
      .split("\n")
      .map(function (line) {
        var m = /^([A-Za-z_][A-Za-z0-9_]*)(=)(.*)$/.exec(line);
        if (!m) return escapeHTML(line);
        return token("key", m[1]) + escapeHTML(m[2]) + token("str", m[3]);
      })
      .join("\n");
  }

  function highlightAll() {
    document.querySelectorAll("pre > code").forEach(function (code) {
      if (code.dataset.highlighted === "1") return;

      var src = code.textContent;
      var lang = detectLang(src);
      var html = null;
      if (lang === "go") html = highlightGo(src);
      else if (lang === "bash") html = highlightBash(src);
      else if (lang === "json") html = highlightJSON(src);
      else if (lang === "dotenv") html = highlightDotenv(src);

      if (html !== null) {
        code.innerHTML = html;
        code.dataset.highlighted = "1";
      }

      var pre = code.parentNode;
      if (lang !== "text" && pre && !pre.querySelector(".lang")) {
        var label = document.createElement("span");
        label.className = "lang";
        label.textContent = lang;
        pre.appendChild(label);
      }
    });
  }

  function addCopyButtons() {
    document.querySelectorAll("pre").forEach(function (pre) {
      if (pre.querySelector(".copy-btn")) return;
      var btn = document.createElement("button");
      btn.className = "copy-btn";
      btn.type = "button";
      btn.textContent = "复制";
      btn.addEventListener("click", function () {
        var code = pre.querySelector("code");
        var text = code ? code.innerText : pre.innerText;
        var done = function () {
          btn.textContent = "已复制";
          setTimeout(function () { btn.textContent = "复制"; }, 1200);
        };
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(text).then(done, function () { fallback(text, done); });
        } else {
          fallback(text, done);
        }
      });
      pre.appendChild(btn);
    });
  }

  function fallback(text, done) {
    var ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand("copy"); done(); } catch (e) { /* ignore */ }
    document.body.removeChild(ta);
  }

  function setupCatalog() {
    var catalog = document.getElementById("catalog");
    if (!catalog) return;

    var modules = Array.prototype.slice.call(catalog.querySelectorAll("details.module"));
    var search = document.getElementById("lesson-search");
    var toggleAll = document.getElementById("toggle-all");
    var empty = document.getElementById("catalog-empty");

    function updateToggleLabel() {
      if (!toggleAll) return;
      var allOpen = modules.every(function (m) { return m.open; });
      toggleAll.textContent = allOpen ? "全部收起" : "全部展开";
    }

    function applyFilter() {
      var q = (search && search.value ? search.value : "").trim().toLowerCase();
      var visible = 0;
      modules.forEach(function (mod) {
        var rows = mod.querySelectorAll(".lesson-row");
        var shown = 0;
        rows.forEach(function (row) {
          var hay = (row.getAttribute("data-search") || row.textContent || "").toLowerCase();
          var hit = !q || hay.indexOf(q) !== -1;
          row.hidden = !hit;
          if (hit) shown++;
        });
        mod.hidden = shown === 0;
        if (q) mod.open = shown > 0;
        visible += shown;
      });
      if (empty) empty.style.display = visible === 0 ? "block" : "none";
      if (toggleAll) toggleAll.disabled = !!q;
      updateToggleLabel();
    }

    if (search) search.addEventListener("input", applyFilter);

    if (toggleAll) {
      toggleAll.addEventListener("click", function () {
        var allOpen = modules.every(function (m) { return m.open; });
        modules.forEach(function (m) { m.open = !allOpen; });
        updateToggleLabel();
      });
    }

    modules.forEach(function (m) {
      m.addEventListener("toggle", updateToggleLabel);
    });

    updateToggleLabel();
  }

  document.addEventListener("DOMContentLoaded", function () {
    highlightAll();
    addCopyButtons();
    setupCatalog();
  });
})();
