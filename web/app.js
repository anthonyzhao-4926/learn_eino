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

  // 把 curl 命令解析成 fetch 请求参数；解析不了就返回 null，不显示执行按钮。
  function parseCurlCommand(src) {
    var trimmed = src.trim();
    if (!/^curl(\s|$)/.test(trimmed)) return null;

    // 先去掉 bash 的换行续行符，再按引号规则切分参数。
    var text = src.replace(/\\\r?\n/g, " ");
    var tokens = [];
    var cur = "";
    var quote = "";
    var hasToken = false;
    for (var i = 0; i < text.length; i++) {
      var ch = text[i];
      if (quote) {
        if (ch === quote) {
          quote = "";
        } else if (quote === '"' && ch === "\\" && i + 1 < text.length) {
          cur += text[++i];
        } else {
          cur += ch;
        }
        continue;
      }
      if (ch === "'" || ch === '"') {
        quote = ch;
        hasToken = true;
        continue;
      }
      if (ch === "\\" && i + 1 < text.length) {
        cur += text[++i];
        hasToken = true;
        continue;
      }
      if (/\s/.test(ch)) {
        if (hasToken) {
          tokens.push(cur);
          cur = "";
          hasToken = false;
        }
      } else {
        cur += ch;
        hasToken = true;
      }
    }
    if (quote) return null;
    if (hasToken) tokens.push(cur);
    if (tokens.length < 2 || tokens[0] !== "curl") return null;

    var method = "";
    var headers = {};
    var body = null;
    var urls = [];
    for (var j = 1; j < tokens.length; j++) {
      var t = tokens[j];
      if (
        t === "-s" ||
        t === "-S" ||
        t === "-sS" ||
        t === "-Ss" ||
        t === "--silent" ||
        t === "--show-error" ||
        t === "-i" ||
        t === "--include" ||
        t === "-L" ||
        t === "--location" ||
        t === "-N" ||
        t === "--no-buffer"
      ) {
        continue;
      }
      if (t === "-X" || t === "--request") {
        if (j + 1 >= tokens.length) return null;
        method = tokens[++j];
        continue;
      }
      if (t === "-H" || t === "--header") {
        if (j + 1 >= tokens.length) return null;
        var header = tokens[++j];
        var colon = header.indexOf(":");
        if (colon > 0) {
          headers[header.slice(0, colon).trim()] = header.slice(colon + 1).trim();
        }
        continue;
      }
      if (t === "-d" || t === "--data" || t === "--data-raw" || t === "--data-binary") {
        if (j + 1 >= tokens.length) return null;
        body = tokens[++j];
        continue;
      }
      if (t === "--json") {
        if (j + 1 >= tokens.length) return null;
        body = tokens[++j];
        if (!headers["Content-Type"] && !headers["content-type"]) {
          headers["Content-Type"] = "application/json";
        }
        continue;
      }
      if (t.charAt(0) === "-") return null;
      urls.push(t);
    }
    if (urls.length !== 1) return null;

    var urlObj;
    try {
      urlObj = new URL(urls[0]);
    } catch (e) {
      return null;
    }
    if (urlObj.protocol !== "http:" && urlObj.protocol !== "https:") return null;
    if (!method) method = body !== null ? "POST" : "GET";
    return {
      method: method.toUpperCase(),
      headers: headers,
      body: body,
      urlObj: urlObj,
    };
  }

  // 页面由本地服务托管时优先同源请求；否则回退到 curl 里写的本地地址。
  // 这样即使换端口或从 file:// 打开讲义，执行按钮也能找到本地接口。
  function curlCandidateURLs(urlObj) {
    var path = urlObj.pathname + urlObj.search;
    var list = [];
    var isLocal = urlObj.hostname === "127.0.0.1" || urlObj.hostname === "localhost";
    if (/^https?:$/.test(location.protocol) && isLocal) {
      list.push(location.origin + path);
    }
    list.push(urlObj.origin + path);
    return list.filter(function (item, index, arr) {
      return arr.indexOf(item) === index;
    });
  }

  async function executeCurl(parsed) {
    var urls = curlCandidateURLs(parsed.urlObj);
    var lastErr = null;
    for (var i = 0; i < urls.length; i++) {
      try {
        var options = { method: parsed.method, headers: parsed.headers };
        if (parsed.body !== null && parsed.method !== "GET" && parsed.method !== "HEAD") {
          options.body = parsed.body;
        }
        var res = await fetch(urls[i], options);
        if ((res.status === 404 || res.status === 405) && i < urls.length - 1) {
          lastErr = new Error("HTTP " + res.status);
          continue;
        }
        var text = await res.text();
        var output = text;
        var contentType = res.headers.get("Content-Type") || "";
        if (contentType.indexOf("application/json") !== -1 || /^\s*[\[{]/.test(text)) {
          try {
            output = JSON.stringify(JSON.parse(text), null, 2);
          } catch (e) {
            /* 不是合法 JSON 时保留原文 */
          }
        }
        return { ok: res.ok, status: res.status, text: output || "(空响应)" };
      } catch (e) {
        lastErr = e;
      }
    }
    throw lastErr || new Error("请求失败");
  }

  function showRunOutput(pre, result, isError) {
    var panel = pre.nextElementSibling;
    if (!panel || !panel.classList || !panel.classList.contains("run-panel")) {
      panel = document.createElement("div");
      panel.className = "run-panel";
      pre.parentNode.insertBefore(panel, pre.nextSibling);
    }
    panel.hidden = false;
    panel.innerHTML = "";

    var text = isError ? result : result.text;
    var html = escapeHTML(text);
    var lang = "";
    if (!isError) {
      var trimmed = text.trim();
      if (trimmed.charAt(0) === "{" || trimmed.charAt(0) === "[") {
        try {
          JSON.parse(text);
          html = highlightJSON(text);
          lang = "JSON";
        } catch (e) {
          /* 不是合法 JSON 时按普通文本显示 */
        }
      }
    }

    var head = document.createElement("div");
    head.className = "run-panel-head" + (isError ? " error" : "");

    var title = document.createElement("span");
    title.textContent = isError
      ? "执行失败"
      : "执行结果 · HTTP " + result.status + (lang ? " · " + lang : "");

    var copyBtn = document.createElement("button");
    copyBtn.type = "button";
    copyBtn.className = "run-copy-btn";
    copyBtn.textContent = "复制";
    copyBtn.addEventListener("click", function () {
      var done = function () {
        copyBtn.textContent = "已复制";
        setTimeout(function () {
          copyBtn.textContent = "复制";
        }, 1200);
      };
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(done, function () {
          fallback(text, done);
        });
      } else {
        fallback(text, done);
      }
    });

    head.appendChild(title);
    head.appendChild(copyBtn);

    var body = document.createElement("pre");
    body.className = "run-panel-body";
    var code = document.createElement("code");
    code.innerHTML = html;
    body.appendChild(code);

    panel.appendChild(head);
    panel.appendChild(body);
  }

  function addRunButtons() {
    document.querySelectorAll("pre").forEach(function (pre) {
      if (pre.querySelector(".run-btn")) return;
      var code = pre.querySelector("code");
      if (!code) return;
      var parsed = parseCurlCommand(code.textContent || "");
      if (!parsed) return;

      var btn = document.createElement("button");
      btn.className = "run-btn";
      btn.type = "button";
      btn.textContent = "执行";
      btn.title = "执行这条 curl 并在下方查看输出";
      btn.addEventListener("click", function () {
        if (btn.disabled) return;
        btn.disabled = true;
        btn.textContent = "执行中…";
        executeCurl(parsed).then(
          function (result) {
            showRunOutput(pre, result, false);
          },
          function (err) {
            var message = String((err && err.message) || err);
            if (err instanceof TypeError) {
              message += "\n请先在当前课程的练习目录执行 go run .";
            }
            showRunOutput(pre, message, true);
          }
        ).then(function () {
          btn.disabled = false;
          btn.textContent = "执行";
        });
      });
      pre.classList.add("has-run");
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
    addRunButtons();
    setupCatalog();
  });
})();
