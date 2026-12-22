// 学习讲义右侧的对话侧边栏：点击右下角「问 Eino」弹出，直接调用本地 Go 服务。
// 依赖页面已加载 style.css 中的 .chat-* 样式。
(function () {
  "use strict";

  // 讲义由 Go 服务托管时（http://127.0.0.1:8080/）优先走同源 /api/chat，改端口也能用；
  // 若讲义是从 file:// 或 IDE 预览/静态服务器打开的，同源请求会 404/405 或失败，
  // 就自动回退到 http://127.0.0.1:8080/api/chat。
  // 需要固定地址时可在页面里预先设置 window.EINO_CHAT_ENDPOINT。
  var candidates = window.EINO_CHAT_ENDPOINT
    ? [window.EINO_CHAT_ENDPOINT]
    : /^https?:$/.test(location.protocol)
      ? ["/api/chat", "http://127.0.0.1:8080/api/chat"]
      : ["http://127.0.0.1:8080/api/chat"];
  var activeEndpoint = candidates[0];

  var STORAGE_KEY = "eino-chat-history";
  var MAX_IMAGES = 4;
  var MAX_IMAGE_DIMENSION = 1024;
  var IMAGE_JPEG_QUALITY = 0.82;
  var history = loadHistory();
  var pendingImages = [];
  var busy = false;

  var host = document.createElement("div");
  host.innerHTML =
    '<button type="button" class="chat-fab" data-role="fab" aria-label="打开 Eino 对话侧边栏">' +
      '<span aria-hidden="true">💬</span><span>问 Eino</span>' +
    "</button>" +
    '<aside class="chat-drawer" data-role="drawer" aria-label="Eino 对话" aria-hidden="true">' +
      '<div class="chat-head">' +
        '<div class="chat-title"><strong>问问 Eino</strong><span>DeepSeek · 支持图片 · 非流式 Generate</span></div>' +
        '<div class="chat-head-actions">' +
          '<button type="button" class="chat-icon-btn" data-role="clear">清空</button>' +
          '<button type="button" class="chat-icon-btn chat-close" data-role="close" aria-label="关闭对话">×</button>' +
        "</div>" +
      "</div>" +
      '<div class="chat-body" data-role="body">' +
        '<div class="chat-empty" data-role="empty">' +
          "<p>关于 Eino 的问题，可以在这里直接问，也可以粘贴或上传图片。</p>" +
          '<p class="chat-empty-hint">支持 JPEG / PNG / GIF / WebP。对话由本地 Go 服务转给 DeepSeek；如果还没启动，请先在 ' +
          "<code>exercises/01-hello-chatmodel</code> 执行 <code>go run .</code>。</p>" +
        "</div>" +
      "</div>" +
      '<div class="chat-attachments" data-role="attachments" hidden></div>' +
      '<form class="chat-form" data-role="form">' +
        '<input type="file" accept="image/jpeg,image/png,image/gif,image/webp" multiple hidden data-role="file">' +
        '<button type="button" class="chat-attach" data-role="attach" aria-label="添加图片" title="添加图片">📎</button>' +
        '<textarea rows="1" placeholder="输入问题或粘贴图片，Enter 发送，Shift+Enter 换行" data-role="input"></textarea>' +
        '<button type="submit" class="chat-send" data-role="send">发送</button>' +
      "</form>" +
      '<div class="chat-foot" data-role="foot"></div>' +
    "</aside>";
  document.body.appendChild(host);

  var fab = host.querySelector('[data-role="fab"]');
  var drawer = host.querySelector('[data-role="drawer"]');
  var body = host.querySelector('[data-role="body"]');
  var empty = host.querySelector('[data-role="empty"]');
  var attachments = host.querySelector('[data-role="attachments"]');
  var form = host.querySelector('[data-role="form"]');
  var fileInput = host.querySelector('[data-role="file"]');
  var attachBtn = host.querySelector('[data-role="attach"]');
  var input = host.querySelector('[data-role="input"]');
  var sendBtn = host.querySelector('[data-role="send"]');
  var clearBtn = host.querySelector('[data-role="clear"]');
  var closeBtn = host.querySelector('[data-role="close"]');
  var foot = host.querySelector('[data-role="foot"]');

  foot.textContent = "接口：" + activeEndpoint + " · API Key 只在服务端";

  function isAllowedImageSrc(src) {
    return (
      typeof src === "string" &&
      (/^data:image\/(?:jpeg|png|gif|webp);base64,/i.test(src) ||
        /^https?:\/\//i.test(src))
    );
  }

  function loadHistory() {
    try {
      var raw = sessionStorage.getItem(STORAGE_KEY);
      if (!raw) return [];
      var arr = JSON.parse(raw);
      if (!Array.isArray(arr)) return [];
      return arr
        .filter(function (m) {
          if (!m || (m.role !== "user" && m.role !== "assistant")) return false;
          var content = typeof m.content === "string" ? m.content : "";
          var images = Array.isArray(m.images) ? m.images.filter(isAllowedImageSrc) : [];
          if (m.role === "assistant") images = [];
          if (!content.trim() && images.length === 0) return false;
          m.content = content;
          if (images.length) m.images = images;
          else delete m.images;
          return true;
        });
    } catch (e) {
      return [];
    }
  }

  function saveHistory() {
    try {
      sessionStorage.setItem(STORAGE_KEY, JSON.stringify(history));
      return;
    } catch (e) {
      /* 图片较多时可能超出 sessionStorage 配额，下面尝试只保留最新一条带图消息的图片 */
    }
    try {
      var trimmed = history.slice();
      var keptImages = false;
      for (var i = trimmed.length - 1; i >= 0; i--) {
        var m = trimmed[i];
        if (m && m.images && m.images.length) {
          if (keptImages) {
            trimmed[i] = { role: m.role, content: m.content };
          } else {
            keptImages = true;
          }
        }
      }
      sessionStorage.setItem(STORAGE_KEY, JSON.stringify(trimmed));
    } catch (e2) {
      /* 隐私模式等场景下忽略存储失败 */
    }
  }

  function scrollToBottom() {
    body.scrollTop = body.scrollHeight;
  }

  function appendMessage(role, content, isError, images) {
    empty.hidden = true;
    var row = document.createElement("div");
    row.className = "chat-msg " + (isError ? "error" : role);

    var roleEl = document.createElement("div");
    roleEl.className = "chat-role";
    roleEl.textContent = isError ? "错误" : role === "user" ? "你" : "Eino";

    var bubble = document.createElement("div");
    bubble.className = "chat-bubble";

    var imgs = Array.isArray(images) ? images.filter(isAllowedImageSrc) : [];
    if (imgs.length) {
      var grid = document.createElement("div");
      grid.className = "chat-images";
      imgs.forEach(function (src) {
        var img = document.createElement("img");
        img.src = src;
        img.alt = "用户发送的图片";
        img.loading = "lazy";
        grid.appendChild(img);
      });
      bubble.appendChild(grid);
    }
    if (content) {
      var textEl = document.createElement("div");
      textEl.className = "chat-text";
      textEl.textContent = content; // 用 textContent 防止 HTML 注入
      bubble.appendChild(textEl);
    }

    row.appendChild(roleEl);
    row.appendChild(bubble);
    body.appendChild(row);
    scrollToBottom();
    return row;
  }

  function appendTyping() {
    empty.hidden = true;
    var row = document.createElement("div");
    row.className = "chat-msg assistant chat-typing";

    var roleEl = document.createElement("div");
    roleEl.className = "chat-role";
    roleEl.textContent = "Eino";

    var bubble = document.createElement("div");
    bubble.className = "chat-bubble";
    for (var i = 0; i < 3; i++) {
      var dot = document.createElement("span");
      dot.className = "chat-dot";
      dot.style.animationDelay = i * 0.15 + "s";
      bubble.appendChild(dot);
    }

    row.appendChild(roleEl);
    row.appendChild(bubble);
    body.appendChild(row);
    scrollToBottom();
    return row;
  }

  function setBusy(value) {
    busy = value;
    sendBtn.disabled = value;
    attachBtn.disabled = value;
    fileInput.disabled = value;
    input.placeholder = value
      ? "正在等待回复…"
      : "输入问题或粘贴图片，Enter 发送，Shift+Enter 换行";
  }

  function autoResize() {
    input.style.height = "auto";
    input.style.height = Math.min(input.scrollHeight, 140) + "px";
  }

  function renderPendingImages() {
    attachments.innerHTML = "";
    if (pendingImages.length === 0) {
      attachments.hidden = true;
      form.classList.remove("has-attachments");
      return;
    }
    attachments.hidden = false;
    form.classList.add("has-attachments");
    pendingImages.forEach(function (item) {
      var wrap = document.createElement("div");
      wrap.className = "chat-attachment";

      var img = document.createElement("img");
      img.src = item.dataUrl;
      img.alt = item.name || "待发送图片";

      var removeBtn = document.createElement("button");
      removeBtn.type = "button";
      removeBtn.className = "chat-attachment-remove";
      removeBtn.setAttribute("aria-label", "移除图片");
      removeBtn.textContent = "×";
      removeBtn.addEventListener("click", function () {
        if (busy) return;
        var index = pendingImages.indexOf(item);
        if (index !== -1) {
          pendingImages.splice(index, 1);
          renderPendingImages();
        }
      });

      wrap.appendChild(img);
      wrap.appendChild(removeBtn);
      attachments.appendChild(wrap);
    });
  }

  function readFileAsDataURL(file) {
    return new Promise(function (resolve, reject) {
      var reader = new FileReader();
      reader.onload = function () {
        resolve(String(reader.result || ""));
      };
      reader.onerror = function () {
        reject(new Error("读取文件失败"));
      };
      reader.readAsDataURL(file);
    });
  }

  function loadImageElement(src) {
    return new Promise(function (resolve, reject) {
      var img = new Image();
      img.onload = function () {
        resolve(img);
      };
      img.onerror = function () {
        reject(new Error("图片解码失败，请换一张图片"));
      };
      img.src = src;
    });
  }

  // 浏览器端先等比缩小并转成 JPEG，避免大图撑爆请求体和 sessionStorage。
  async function imageFileToDataURL(file) {
    if (!file || !/^image\//i.test(file.type || "")) {
      throw new Error("只支持图片文件");
    }
    if (file.size > 20 * 1024 * 1024) {
      throw new Error("单张图片不能超过 20 MB");
    }

    var original = await readFileAsDataURL(file);
    var img = await loadImageElement(original);
    var width = img.naturalWidth || img.width;
    var height = img.naturalHeight || img.height;
    if (!width || !height) {
      throw new Error("图片尺寸无效");
    }

    var scale = Math.min(1, MAX_IMAGE_DIMENSION / Math.max(width, height));
    var targetWidth = Math.max(1, Math.round(width * scale));
    var targetHeight = Math.max(1, Math.round(height * scale));

    var canvas = document.createElement("canvas");
    canvas.width = targetWidth;
    canvas.height = targetHeight;
    var ctx = canvas.getContext("2d");
    if (!ctx) {
      return original;
    }
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, targetWidth, targetHeight);
    ctx.drawImage(img, 0, 0, targetWidth, targetHeight);
    try {
      return canvas.toDataURL("image/jpeg", IMAGE_JPEG_QUALITY);
    } catch (e) {
      return original;
    }
  }

  async function addFiles(files) {
    if (busy) return;
    var list = Array.prototype.slice.call(files || []).filter(function (file) {
      return file && /^image\//i.test(file.type || "");
    });
    if (list.length === 0) return;

    var remaining = MAX_IMAGES - pendingImages.length;
    if (remaining <= 0) {
      appendMessage("error", "每条消息最多添加 " + MAX_IMAGES + " 张图片", true);
      return;
    }

    var toAdd = list.slice(0, remaining);
    var skipped = list.length - toAdd.length;
    for (var i = 0; i < toAdd.length; i++) {
      try {
        var dataUrl = await imageFileToDataURL(toAdd[i]);
        if (busy || pendingImages.length >= MAX_IMAGES) break;
        pendingImages.push({ dataUrl: dataUrl, name: toAdd[i].name || "" });
      } catch (err) {
        appendMessage("error", "处理图片失败：" + String((err && err.message) || err), true);
      }
    }
    if (skipped > 0) {
      appendMessage(
        "error",
        "每条消息最多添加 " + MAX_IMAGES + " 张图片，已忽略多余的 " + skipped + " 张",
        true
      );
    }
    renderPendingImages();
  }

  async function send(text, images) {
    var imgs = Array.isArray(images) ? images.slice() : [];
    var userMessage = { role: "user", content: text };
    if (imgs.length) userMessage.images = imgs;
    history.push(userMessage);
    saveHistory();
    appendMessage("user", text, false, imgs);
    input.value = "";
    pendingImages = [];
    renderPendingImages();
    autoResize();
    setBusy(true);
    var typing = appendTyping();

    var lastErr = null;
    try {
      var res = null;

      // 依次尝试候选接口：同源 /api/chat → http://127.0.0.1:8080/api/chat。
      // 同源返回 404/405 说明当前页面不是我们的 Go 服务（例如 IDE 预览服务器），换下一个。
      for (var i = 0; i < candidates.length; i++) {
        var candidate = candidates[i];
        try {
          var attempt = await fetch(candidate, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ messages: history }),
          });
          if (attempt.status === 404 || attempt.status === 405) {
            lastErr = new Error("HTTP " + attempt.status);
            continue;
          }
          res = attempt;
          activeEndpoint = candidate;
          foot.textContent = "接口：" + activeEndpoint + " · API Key 只在服务端";
          break;
        } catch (e) {
          lastErr = e;
        }
      }

      if (!res) {
        if (lastErr && /HTTP (404|405)/.test(lastErr.message)) {
          throw new Error(
            "没有找到可用的对话接口（已尝试：" +
              candidates.join("、") +
              "）。请先在 exercises/01-hello-chatmodel 目录执行 go run ."
          );
        }
        throw lastErr || new Error("无法连接到本地服务");
      }

      var data = null;
      try {
        data = await res.json();
      } catch (e) {
        /* 非 JSON 响应，下面按 HTTP 状态报错 */
      }
      if (!res.ok) {
        throw new Error((data && data.error) || "请求失败：HTTP " + res.status);
      }
      var reply = (data && data.reply) || "";
      typing.remove();
      history.push({ role: "assistant", content: reply });
      saveHistory();
      appendMessage("assistant", reply);
    } catch (err) {
      typing.remove();
      var msg = String((err && err.message) || err);
      // fetch 网络层失败（服务没启动、端口不对等）会抛 TypeError
      if (err instanceof TypeError || lastErr instanceof TypeError) {
        msg =
          "连接不上本地服务（已尝试：" +
          candidates.join("、") +
          "）。请先在 exercises/01-hello-chatmodel 目录执行 go run .";
      }
      appendMessage("error", msg, true);
    } finally {
      setBusy(false);
      input.focus();
    }
  }

  function openDrawer() {
    drawer.classList.add("open");
    drawer.setAttribute("aria-hidden", "false");
    fab.hidden = true;
    input.focus();
  }

  function closeDrawer() {
    drawer.classList.remove("open");
    drawer.setAttribute("aria-hidden", "true");
    fab.hidden = false;
  }

  // 恢复上次在本标签页里的对话
  history.forEach(function (m) {
    appendMessage(m.role, m.content, false, m.images);
  });

  fab.addEventListener("click", openDrawer);
  closeBtn.addEventListener("click", closeDrawer);
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && drawer.classList.contains("open")) {
      closeDrawer();
    }
  });

  attachBtn.addEventListener("click", function () {
    if (!busy) fileInput.click();
  });

  fileInput.addEventListener("change", function () {
    addFiles(fileInput.files);
    fileInput.value = "";
  });

  input.addEventListener("paste", function (e) {
    var clipboard = e.clipboardData;
    if (!clipboard) return;
    var files = [];
    if (clipboard.items) {
      for (var i = 0; i < clipboard.items.length; i++) {
        var item = clipboard.items[i];
        if (item.kind === "file" && /^image\//i.test(item.type || "")) {
          var file = item.getAsFile();
          if (file) files.push(file);
        }
      }
    }
    if (files.length === 0) return;
    var hasText = Array.prototype.indexOf.call(clipboard.types || [], "text/plain") !== -1;
    if (!hasText) e.preventDefault();
    addFiles(files);
  });

  function hasDraggedFiles(e) {
    var dt = e.dataTransfer;
    return !!dt && Array.prototype.indexOf.call(dt.types || [], "Files") !== -1;
  }

  ["dragenter", "dragover"].forEach(function (name) {
    drawer.addEventListener(name, function (e) {
      if (!hasDraggedFiles(e)) return;
      e.preventDefault();
      drawer.classList.add("drag-over");
    });
  });
  drawer.addEventListener("dragleave", function (e) {
    if (!drawer.contains(e.relatedTarget)) {
      drawer.classList.remove("drag-over");
    }
  });
  drawer.addEventListener("drop", function (e) {
    if (!hasDraggedFiles(e)) return;
    e.preventDefault();
    drawer.classList.remove("drag-over");
    addFiles(e.dataTransfer.files);
  });

  form.addEventListener("submit", function (e) {
    e.preventDefault();
    if (busy) return;
    var text = input.value.trim();
    if (!text && pendingImages.length === 0) return;
    var images = pendingImages.map(function (item) {
      return item.dataUrl;
    });
    send(text, images);
  });

  input.addEventListener("keydown", function (e) {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      if (!busy && (input.value.trim() || pendingImages.length > 0)) form.requestSubmit();
    }
  });

  input.addEventListener("input", autoResize);

  clearBtn.addEventListener("click", function () {
    if (busy) return;
    history = [];
    saveHistory();
    pendingImages = [];
    renderPendingImages();
    body.querySelectorAll(".chat-msg").forEach(function (n) {
      n.remove();
    });
    empty.hidden = false;
    input.value = "";
    autoResize();
    input.focus();
  });
})();
