// 学习讲义右侧的对话侧边栏：点击右下角「问 Eino」弹出，直接调用本地 Go 服务。
// 依赖页面已加载 style.css 中的 .chat-* 样式。
(function () {
  "use strict";

  // 讲义由 Go 服务托管时（http://127.0.0.1:8080/）优先走同源接口，改端口也能用；
  // 若讲义是从 file:// 或 IDE 预览/静态服务器打开的，同源请求会 404/405 或失败，
  // 就自动回退到 http://127.0.0.1:8080/...。
  // 需要固定地址时可在页面里预先设置 window.EINO_CHAT_ENDPOINT。
  // 页面还可通过 window.EINO_CHAT_STREAMING 提供流式 / 非流式切换开关：
  // 流式走 /api/stream（SSE），非流式走 /api/chat（Generate）。
  var STREAMING_ENABLED = !!window.EINO_CHAT_STREAMING;
  function buildCandidates(streamFirst) {
    if (window.EINO_CHAT_ENDPOINT) return [window.EINO_CHAT_ENDPOINT];
    var paths = streamFirst ? ["/api/stream", "/api/chat"] : ["/api/chat"];
    var hosts = /^https?:$/.test(location.protocol)
      ? ["", "http://127.0.0.1:8080"]
      : ["http://127.0.0.1:8080"];
    var list = [];
    hosts.forEach(function (host) {
      paths.forEach(function (path) {
        list.push(host + path);
      });
    });
    return list;
  }
  var streamCandidates = buildCandidates(STREAMING_ENABLED);
  var chatCandidates = buildCandidates(false);
  var activeEndpoint = STREAMING_ENABLED ? streamCandidates[0] : chatCandidates[0];

  // 本课页面可通过 window.EINO_ENABLE_REASONING 开启「推理模式」：
  // 改用 /api/reason 调用 deepseek-reasoner，并在回复里展示思考过程。
  var REASONING_ENABLED = !!window.EINO_ENABLE_REASONING;
  var REASONING_STORAGE_KEY = "eino-chat-reasoning";
  var reasonCandidates = window.EINO_REASON_ENDPOINT
    ? [window.EINO_REASON_ENDPOINT]
    : streamCandidates.map(function (url) {
        return url.replace(/\/api\/(?:chat|stream)\/?$/, "/api/reason");
      }).filter(function (url, index, list) {
        return list.indexOf(url) === index;
      });
  var activeReasonEndpoint = reasonCandidates[0];
  var reasoningEnabled = REASONING_ENABLED && loadReasoningPref();
  var STREAMING_STORAGE_KEY = "eino-chat-streaming";
  var streamingEnabled = STREAMING_ENABLED && !REASONING_ENABLED && loadStreamingPref();

  var STORAGE_KEY = "eino-chat-history";
  var MAX_IMAGES = 4;
  var MAX_IMAGE_DIMENSION = 1024;
  var IMAGE_JPEG_QUALITY = 0.82;
  var history = loadHistory();
  var pendingImages = [];
  var busy = false;

  function isStreamEndpoint(url) {
    return /\/api\/stream\/?$/.test(url || "");
  }

  function streamingActive() {
    return STREAMING_ENABLED && !reasoningEnabled && streamingEnabled && isStreamEndpoint(activeEndpoint);
  }

  function currentEndpoints() {
    if (reasoningEnabled) return reasonCandidates;
    return streamingEnabled ? streamCandidates : chatCandidates;
  }

  function loadReasoningPref() {
    try {
      var raw = sessionStorage.getItem(REASONING_STORAGE_KEY);
      if (raw === "0") return false;
      if (raw === "1") return true;
    } catch (e) {
      /* 隐私模式等场景下忽略存储失败 */
    }
    return true;
  }

  function saveReasoningPref() {
    try {
      sessionStorage.setItem(REASONING_STORAGE_KEY, reasoningEnabled ? "1" : "0");
    } catch (e) {
      /* 隐私模式等场景下忽略存储失败 */
    }
  }

  function loadStreamingPref() {
    try {
      var raw = sessionStorage.getItem(STREAMING_STORAGE_KEY);
      if (raw === "0") return false;
      if (raw === "1") return true;
    } catch (e) {
      /* 隐私模式等场景下忽略存储失败 */
    }
    return true;
  }

  function saveStreamingPref() {
    try {
      sessionStorage.setItem(STREAMING_STORAGE_KEY, streamingEnabled ? "1" : "0");
    } catch (e) {
      /* 隐私模式等场景下忽略存储失败 */
    }
  }

  var host = document.createElement("div");
  host.innerHTML =
    '<button type="button" class="chat-fab" data-role="fab" aria-label="打开 Eino 对话侧边栏">' +
      '<span aria-hidden="true">💬</span><span>问 Eino</span>' +
    "</button>" +
    '<aside class="chat-drawer" data-role="drawer" aria-label="Eino 对话" aria-hidden="true">' +
      '<div class="chat-head">' +
        '<div class="chat-title"><strong>问问 Eino</strong><span data-role="subtitle">DeepSeek · 支持图片 · 非流式 Generate</span></div>' +
        '<div class="chat-head-actions">' +
          '<button type="button" class="chat-icon-btn chat-reason-btn" data-role="reasoning"' + (REASONING_ENABLED ? "" : " hidden") + ' aria-pressed="false">推理模式</button>' +
          '<button type="button" class="chat-icon-btn chat-stream-btn" data-role="streaming"' + (STREAMING_ENABLED && !REASONING_ENABLED ? "" : " hidden") + ' aria-pressed="false">流式</button>' +
          '<button type="button" class="chat-icon-btn" data-role="clear">清空</button>' +
          '<button type="button" class="chat-icon-btn chat-close" data-role="close" aria-label="关闭对话">×</button>' +
        "</div>" +
      "</div>" +
      '<div class="chat-body" data-role="body">' +
        '<div class="chat-empty" data-role="empty">' +
          (REASONING_ENABLED
            ? "<p>关于 Eino 的问题，可以在这里直接问；顶部「推理模式」可切换 deepseek-reasoner，并在回复里查看思考过程。</p>" +
              '<p class="chat-empty-hint">推理模式默认开启且只演示文本消息；点击顶部「推理模式」可切回普通对话。</p>'
            : STREAMING_ENABLED
              ? "<p>关于 Eino 的问题，可以在这里直接问。</p>" +
                '<p class="chat-empty-hint">顶部「流式 / 非流式」可切换：流式走 <code>POST /api/stream</code>（SSE），非流式走 <code>POST /api/chat</code>。如果还没启动，请先在当前课程的练习目录执行 <code>go run .</code>。</p>'
              : "<p>关于 Eino 的问题，可以在这里直接问，也可以粘贴或上传图片。</p>" +
                '<p class="chat-empty-hint">支持 JPEG / PNG / GIF / WebP。对话由本地 Go 服务转给 DeepSeek；如果还没启动，请先在当前课程的练习目录执行 <code>go run .</code>。</p>') +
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
  var reasonBtn = host.querySelector('[data-role="reasoning"]');
  var streamBtn = host.querySelector('[data-role="streaming"]');
  var subtitle = host.querySelector('[data-role="subtitle"]');
  var foot = host.querySelector('[data-role="foot"]');

  function updateReasonUI() {
    if (REASONING_ENABLED) {
      reasonBtn.classList.toggle("active", reasoningEnabled);
      reasonBtn.setAttribute("aria-pressed", reasoningEnabled ? "true" : "false");
      reasonBtn.title = reasoningEnabled
        ? "当前使用 deepseek-reasoner 并展示思考过程，点击切回普通对话"
        : "点击切换到 deepseek-reasoner 并展示思考过程";
      subtitle.textContent = reasoningEnabled
        ? "deepseek-reasoner · 展示思考过程"
        : STREAMING_ENABLED
          ? (streamingActive()
              ? "deepseek-chat · 流式 Stream · SSE"
              : "deepseek-chat · 支持图片 · 非流式 Generate")
          : "deepseek-chat · 支持图片 · 非流式 Generate";
    } else {
      reasonBtn.hidden = true;
    }
    if (STREAMING_ENABLED && !REASONING_ENABLED) {
      streamBtn.hidden = false;
      streamBtn.classList.toggle("active", streamingActive());
      streamBtn.setAttribute("aria-pressed", streamingActive() ? "true" : "false");
      streamBtn.textContent = streamingActive() ? "流式" : "非流式";
      streamBtn.title = streamingActive()
        ? "当前为流式回复（SSE），点击切换为非流式（Generate）"
        : "当前为非流式回复（Generate），点击切换为流式（SSE）";
    }
    if (STREAMING_ENABLED && !REASONING_ENABLED) {
      subtitle.textContent = streamingActive()
        ? "deepseek-chat · 流式 Stream · SSE"
        : "deepseek-chat · 支持图片 · 非流式 Generate";
    }
    if (STREAMING_ENABLED) {
      attachBtn.hidden = streamingActive();
      if (!busy) {
        input.placeholder = streamingActive()
          ? "输入问题，Enter 发送，Shift+Enter 换行"
          : "输入问题或粘贴图片，Enter 发送，Shift+Enter 换行";
      }
    }
    foot.textContent =
      "接口：" + (reasoningEnabled ? activeReasonEndpoint : activeEndpoint) + " · API Key 只在服务端";
  }

  updateReasonUI();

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
          var reasoning = typeof m.reasoning === "string" ? m.reasoning : "";
          if (m.role === "assistant") images = [];
          if (!content.trim() && images.length === 0 && !reasoning.trim()) return false;
          m.content = content;
          if (images.length) m.images = images;
          else delete m.images;
          if (m.role === "assistant" && reasoning.trim()) m.reasoning = reasoning;
          else delete m.reasoning;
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
            var trimmedMsg = { role: m.role, content: m.content };
            if (m.reasoning) trimmedMsg.reasoning = m.reasoning;
            trimmed[i] = trimmedMsg;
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

  function appendMessage(role, content, isError, images, reasoning) {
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
    var reasonText = typeof reasoning === "string" ? reasoning.trim() : "";
    if (!isError && reasonText) {
      var details = document.createElement("details");
      details.className = "chat-reasoning";
      details.open = true;
      var summary = document.createElement("summary");
      summary.textContent = "思考过程";
      var reasonBody = document.createElement("div");
      reasonBody.className = "chat-reasoning-body";
      reasonBody.textContent = reasonText;
      details.appendChild(summary);
      details.appendChild(reasonBody);
      bubble.appendChild(details);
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

  // 解析一段 SSE 事件，onEvent 返回 true 时停止继续读取。
  function handleSSEBlock(raw, onEvent) {
    var lines = raw.split("\n");
    for (var i = 0; i < lines.length; i++) {
      var line = lines[i].trim();
      if (line.indexOf("data:") !== 0) continue;
      var payload = line.slice(5).trim();
      if (!payload) continue;
      var event = JSON.parse(payload);
      if (onEvent(event) === true) return true;
    }
    return false;
  }

  // 读取 fetch 的响应体，边收边解析 SSE 事件。
  async function consumeSSE(res, onEvent) {
    if (!res.body || !res.body.getReader) {
      var text = await res.text();
      var blocks = text.split("\n\n");
      for (var i = 0; i < blocks.length; i++) {
        if (handleSSEBlock(blocks[i], onEvent)) break;
      }
      return;
    }

    var reader = res.body.getReader();
    var decoder = new TextDecoder();
    var buffer = "";
    var stopped = false;
    try {
      while (!stopped) {
        var part = await reader.read();
        if (part.done) break;
        buffer += decoder.decode(part.value, { stream: true });
        var boundary;
        while ((boundary = buffer.indexOf("\n\n")) !== -1) {
          var raw = buffer.slice(0, boundary);
          buffer = buffer.slice(boundary + 2);
          if (handleSSEBlock(raw, onEvent)) {
            stopped = true;
            break;
          }
        }
      }
      if (!stopped) {
        buffer += decoder.decode();
        if (buffer.trim()) handleSSEBlock(buffer, onEvent);
      }
    } finally {
      try {
        var cancelPromise = reader.cancel();
        if (cancelPromise && cancelPromise.catch) cancelPromise.catch(function () {});
      } catch (e) {
        /* 忽略取消读取失败 */
      }
    }
  }

  function setBusy(value) {
    busy = value;
    sendBtn.disabled = value;
    attachBtn.disabled = value;
    fileInput.disabled = value;
    input.placeholder = value
      ? "正在等待回复…"
      : streamingActive()
        ? "输入问题，Enter 发送，Shift+Enter 换行"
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
    if (streamingActive()) {
      appendMessage("error", "本课流式接口只演示文本消息，不支持图片。", true);
      return;
    }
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
      var endpoints = currentEndpoints();
      var requestMessages = history.map(function (m) {
        var out = { role: m.role, content: m.content };
        if (m.images && m.images.length) out.images = m.images;
        return out;
      });

      // 依次尝试候选接口：同源 /api/chat（或 /api/reason）→ http://127.0.0.1:8080/...
      // 同源返回 404/405 说明当前页面不是我们的 Go 服务（例如 IDE 预览服务器），换下一个。
      for (var i = 0; i < endpoints.length; i++) {
        var candidate = endpoints[i];
        try {
          var attempt = await fetch(candidate, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ messages: requestMessages }),
          });
          if (attempt.status === 404 || attempt.status === 405) {
            lastErr = new Error("HTTP " + attempt.status);
            continue;
          }
          res = attempt;
          if (reasoningEnabled) {
            activeReasonEndpoint = candidate;
          } else {
            activeEndpoint = candidate;
            if (STREAMING_ENABLED && streamingEnabled && !isStreamEndpoint(candidate)) {
              // 流式接口不存在（例如旧课程服务）时，这次回退到了 /api/chat，开关也同步为“非流式”。
              streamingEnabled = false;
              saveStreamingPref();
            }
          }
          updateReasonUI();
          break;
        } catch (e) {
          lastErr = e;
        }
      }

      if (!res) {
        if (lastErr && /HTTP (404|405)/.test(lastErr.message)) {
          throw new Error(
            "没有找到可用的对话接口（已尝试：" +
              endpoints.join("、") +
              "）。请先在当前课程的练习目录执行 go run ."
          );
        }
        throw lastErr || new Error("无法连接到本地服务");
      }

      var reply = "";
      var reasoning = "";
      var contentType = res.headers.get("Content-Type") || "";
      var isSSE = !reasoningEnabled && contentType.indexOf("text/event-stream") !== -1;
      if (isSSE) {
        var streamedReply = "";
        var streamTextEl = null;
        var streamFailed = null;
        try {
          await consumeSSE(res, function (event) {
            if (event.error) {
              throw new Error(event.error);
            }
            if (event.delta) {
              if (!streamTextEl) {
                typing.remove();
                var streamRow = appendMessage("assistant", "", false);
                var streamBubble = streamRow.querySelector(".chat-bubble");
                streamTextEl = document.createElement("div");
                streamTextEl.className = "chat-text streaming";
                streamBubble.appendChild(streamTextEl);
              }
              streamedReply += event.delta;
              streamTextEl.textContent = streamedReply;
              scrollToBottom();
            }
            if (event.done) {
              if (event.reply) streamedReply = event.reply;
              return true;
            }
            return false;
          });
        } catch (streamErr) {
          streamFailed = streamErr;
        }
        if (streamTextEl) streamTextEl.classList.remove("streaming");
        if (streamFailed) throw streamFailed;
        if (!streamTextEl && streamedReply) {
          typing.remove();
          appendMessage("assistant", streamedReply, false);
        }
        typing.remove();
        reply = streamedReply;
      } else {
        var data = null;
        try {
          data = await res.json();
        } catch (e) {
          /* 非 JSON 响应，下面按 HTTP 状态报错 */
        }
        if (!res.ok) {
          throw new Error((data && data.error) || "请求失败：HTTP " + res.status);
        }
        reply = (data && data.reply) || "";
        reasoning = (data && data.reasoning_content) || "";
        typing.remove();
        appendMessage("assistant", reply, false, undefined, reasoning);
      }
      var assistantMessage = { role: "assistant", content: reply };
      if (reasoning) assistantMessage.reasoning = reasoning;
      history.push(assistantMessage);
      saveHistory();
    } catch (err) {
      typing.remove();
      var msg = String((err && err.message) || err);
      // fetch 网络层失败（服务没启动、端口不对等）会抛 TypeError
      if (err instanceof TypeError || lastErr instanceof TypeError) {
        msg =
          "连接不上本地服务（已尝试：" +
          currentEndpoints().join("、") +
          "）。请先在当前课程的练习目录执行 go run .";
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
    appendMessage(m.role, m.content, false, m.images, m.reasoning);
  });

  fab.addEventListener("click", openDrawer);
  closeBtn.addEventListener("click", closeDrawer);
  if (REASONING_ENABLED) {
    reasonBtn.addEventListener("click", function () {
      if (busy) return;
      reasoningEnabled = !reasoningEnabled;
      saveReasoningPref();
      updateReasonUI();
      input.focus();
    });
  }
  if (STREAMING_ENABLED && !REASONING_ENABLED) {
    streamBtn.addEventListener("click", function () {
      if (busy) return;
      streamingEnabled = !streamingEnabled;
      saveStreamingPref();
      activeEndpoint = streamingEnabled ? streamCandidates[0] : chatCandidates[0];
      updateReasonUI();
      input.focus();
    });
  }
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
    if (reasoningEnabled && pendingImages.length > 0) {
      appendMessage("error", "推理模式只演示文本消息：请点击顶部「推理模式」切回普通对话后再发送图片。", true);
      return;
    }
    if (streamingActive() && pendingImages.length > 0) {
      appendMessage("error", "本课流式接口只演示文本消息，不支持图片。", true);
      return;
    }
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
