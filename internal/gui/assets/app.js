const rows = document.querySelector("#processRows");
const emptyState = document.querySelector("#emptyState");
const processCount = document.querySelector("#processCount");
const daemonState = document.querySelector("#daemonState");
const refreshBtn = document.querySelector("#refreshBtn");
const startForm = document.querySelector("#startForm");
const logs = document.querySelector("#logs");
const logTitle = document.querySelector("#logTitle");
const clearLogBtn = document.querySelector("#clearLogBtn");
const detailsTitle = document.querySelector("#detailsTitle");
const detailsBody = document.querySelector("#detailsBody");
const copyConfigBtn = document.querySelector("#copyConfigBtn");
const composeFile = document.querySelector("#composeFile");
const pickComposeBtn = document.querySelector("#pickComposeBtn");
const loadComposeBtn = document.querySelector("#loadComposeBtn");
const composeUpBtn = document.querySelector("#composeUpBtn");
const composeDownBtn = document.querySelector("#composeDownBtn");
const composeRows = document.querySelector("#composeRows");
const composeEmpty = document.querySelector("#composeEmpty");
const composeSummary = document.querySelector("#composeSummary");
const composeCheckAll = document.querySelector("#composeCheckAll");
const toast = document.querySelector("#toast");

let selectedName = "";
let selectedProcess = null;
let processes = [];
let composeState = null;
let stream = null;

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });
  const payload = await response.json().catch(() => ({
    success: false,
    message: "invalid response",
  }));
  if (!response.ok || !payload.success) {
    throw new Error(payload.message || `HTTP ${response.status}`);
  }
  return payload.data;
}

function showToast(message) {
  toast.textContent = message;
  toast.hidden = false;
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => {
    toast.hidden = true;
  }, 2600);
}

function statusBadge(status) {
  return `<span class="badge ${escapeHtml(status)}">${escapeHtml(status)}</span>`;
}

function commandLine(proc) {
  return [proc.command, ...(proc.args || [])].filter(Boolean).join(" ");
}

function envLines(env) {
  return Object.entries(env || {})
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, value]) => `${key}=${value}`);
}

function configText(proc) {
  const lines = [
    `name: ${proc.name}`,
    `status: ${proc.status}`,
    `pid: ${proc.pid || "-"}`,
    `command: ${proc.command || ""}`,
    `args: ${(proc.args || []).join(" ")}`,
    `cwd: ${proc.cwd || ""}`,
    `log_file: ${proc.log_file || ""}`,
  ];

  const env = envLines(proc.env);
  if (env.length > 0) {
    lines.push("env:");
    for (const line of env) {
      lines.push(`  ${line}`);
    }
  } else {
    lines.push("env: {}");
  }

  lines.push("");
  lines.push("wpm start command:");
  lines.push(formatStartCommand(proc));
  return lines.join("\n");
}

function composeServiceAsProcess(service) {
  return {
    name: service.proc_name,
    command: service.command,
    args: service.args || [],
    cwd: service.cwd || "",
    env: service.env || {},
    status: service.status || "stopped",
    pid: service.pid || 0,
    log_file: service.log_file || "",
  };
}

function quoteArg(value) {
  const text = String(value || "");
  if (!text) return '""';
  if (!/[\s"]/g.test(text)) return text;
  return `"${text.replaceAll('"', '\\"')}"`;
}

function formatStartCommand(proc) {
  const parts = ["wpm", "start", quoteArg(proc.name)];
  if (proc.cwd) {
    parts.push("--cwd", quoteArg(proc.cwd));
  }
  for (const line of envLines(proc.env)) {
    parts.push("--env", quoteArg(line));
  }
  parts.push("--", quoteArg(proc.command));
  for (const arg of proc.args || []) {
    parts.push(quoteArg(arg));
  }
  return parts.join(" ");
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function classifyLogLine(line) {
  const text = String(line || "");
  if (/\b(fatal|panic|error|exception|failed|失败)\b/i.test(text)) return "error";
  if (/\b(warn|warning|timeout|retry|跳过)\b/i.test(text)) return "warn";
  if (/\b(success|started|running|listening|ready|ok|成功)\b/i.test(text)) return "success";
  if (/\b(debug|trace)\b/i.test(text)) return "debug";
  if (/\b(info|starting|stopping|shutting down)\b/i.test(text)) return "info";
  return "plain";
}

function highlightLogLine(line) {
  const raw = String(line || "");
  const protectedPattern = /(https?:\/\/[^\s"'<>]+|(?:[A-Za-z]:\\|\/)[^\s"'<>]+)/g;
  let html = "";
  let lastIndex = 0;
  let match;

  while ((match = protectedPattern.exec(raw))) {
    html += highlightPlainLogText(raw.slice(lastIndex, match.index));
    const token = match[0];
    const cls = token.startsWith("http") ? "log-url" : "log-path";
    html += `<span class="${cls}">${escapeHtml(token)}</span>`;
    lastIndex = match.index + token.length;
  }

  html += highlightPlainLogText(raw.slice(lastIndex));
  return html;
}

function highlightPlainLogText(text) {
  return escapeHtml(text)
    .replace(
      /(\b\d{4}[-/]\d{2}[-/]\d{2}[ T]\d{2}:\d{2}:\d{2}(?:\.\d+)?\b)/g,
      '<span class="log-time">$1</span>',
    )
    .replace(
      /(\b(?:TRACE|DEBUG|INFO|WARN|WARNING|ERROR|FATAL|PANIC)\b)/gi,
      '<span class="log-level">$1</span>',
    )
    .replace(/(\b(?:GET|POST|PUT|PATCH|DELETE)\b)/g, '<span class="log-method">$1</span>')
    .replace(/(^|[\s:[(])([1-5]\d{2})(?=$|[\s,\])])/g, '$1<span class="log-code">$2</span>');
}

function appendLogLine(line) {
  const item = document.createElement("div");
  item.className = `log-line ${classifyLogLine(line)}`;
  item.innerHTML = highlightLogLine(line || " ");
  logs.appendChild(item);

  while (logs.children.length > 1500) {
    logs.removeChild(logs.firstChild);
  }
  logs.scrollTop = logs.scrollHeight;
}

function encodeName(name) {
  return encodeURIComponent(name);
}

async function loadProcesses() {
  try {
    const list = await api("/api/processes");
    processes = list || [];
    daemonState.textContent = "daemon online";
    daemonState.className = "state ok";
    renderProcesses(processes);
    if (selectedProcess) {
      const refreshed = processes.find((proc) => proc.name === selectedProcess.name);
      if (refreshed) {
        renderDetails(refreshed);
      }
    }
  } catch (error) {
    processes = [];
    daemonState.textContent = "daemon offline";
    daemonState.className = "state err";
    renderProcesses([]);
    showToast(error.message);
  }
}

function renderProcesses(list) {
  processCount.textContent = `${list.length}`;
  emptyState.classList.toggle("show", list.length === 0);
  rows.innerHTML = list
    .sort((a, b) => a.name.localeCompare(b.name))
    .map((proc) => {
      const running = proc.status === "running";
      return `
        <tr data-name="${escapeHtml(proc.name)}">
          <td><strong>${escapeHtml(proc.name)}</strong></td>
          <td>${statusBadge(proc.status)}</td>
          <td>${proc.pid || "-"}</td>
          <td class="cwd" title="${escapeHtml(proc.cwd || "")}">${escapeHtml(proc.cwd || "-")}</td>
          <td class="cmd" title="${escapeHtml(commandLine(proc))}">${escapeHtml(commandLine(proc))}</td>
          <td>
            <div class="actions">
              <button class="secondary" data-action="details">详情</button>
              <button class="secondary" data-action="logs">日志</button>
              <button class="secondary" data-action="${running ? "stop" : "start"}">${running ? "停止" : "启动"}</button>
              <button class="secondary" data-action="restart">重启</button>
              <button class="danger" data-action="remove">删除</button>
            </div>
          </td>
        </tr>`;
    })
    .join("");
}

function renderCompose(info) {
  composeState = info;
  const services = info?.services || [];
  composeSummary.textContent = info ? `${info.name} / ${services.length} services` : "未加载";
  composeEmpty.classList.toggle("show", services.length === 0);
  composeUpBtn.disabled = services.length === 0;
  composeDownBtn.disabled = services.length === 0;
  composeCheckAll.checked = services.length > 0;

  composeRows.innerHTML = services
    .map((svc) => `
      <tr data-service="${escapeHtml(svc.name)}" data-proc="${escapeHtml(svc.proc_name)}">
        <td><input class="compose-check" type="checkbox" checked /></td>
        <td><strong>${escapeHtml(svc.name)}</strong></td>
        <td class="cmd" title="${escapeHtml(svc.proc_name)}">${escapeHtml(svc.proc_name)}</td>
        <td>${statusBadge(svc.status || "stopped")}</td>
        <td class="cwd" title="${escapeHtml(svc.cwd || "")}">${escapeHtml(svc.cwd || "-")}</td>
        <td class="cmd" title="${escapeHtml(commandLine(composeServiceAsProcess(svc)))}">${escapeHtml(commandLine(composeServiceAsProcess(svc)))}</td>
        <td>
          <div class="actions">
            <button class="secondary" data-compose-action="details">详情</button>
            <button class="secondary" data-compose-action="logs">日志</button>
          </div>
        </td>
      </tr>`)
    .join("");
}

async function loadCompose() {
  const file = composeFile.value.trim();
  if (!file) {
    showToast("请输入 compose 文件路径");
    return;
  }
  const info = await api(`/api/compose?file=${encodeURIComponent(file)}`);
  renderCompose(info);
  showToast(`${info.name}: compose 已加载`);
}

function selectedComposeServices() {
  return [...composeRows.querySelectorAll("tr[data-service]")]
    .filter((row) => row.querySelector(".compose-check")?.checked)
    .map((row) => row.dataset.service);
}

async function composeAction(action) {
  if (!composeState) {
    showToast("请先加载 compose 文件");
    return;
  }
  const services = selectedComposeServices();
  if (services.length === 0) {
    showToast("请选择至少一个服务");
    return;
  }

  const result = await api(`/api/compose/${action}`, {
    method: "POST",
    body: JSON.stringify({
      file: composeState.file,
      services,
    }),
  });
  renderCompose(result.compose);
  await loadProcesses();

  const changed = action === "up" ? result.started || [] : result.removed || result.stopped || [];
  const failed = result.errors ? Object.keys(result.errors).length : 0;
  showToast(`${composeState.name}: ${action} ${changed.length} 个服务${failed ? `，${failed} 个失败` : ""}`);
}

async function processAction(name, action) {
  if (action === "details") {
    const proc = processes.find((item) => item.name === name) || (await api(`/api/processes/${encodeName(name)}`));
    renderDetails(proc);
    return;
  }

  if (action === "logs") {
    attachLogs(name);
    return;
  }

  const path =
    action === "start"
      ? `/api/processes/start`
      : action === "remove"
        ? `/api/processes/${encodeName(name)}`
        : `/api/processes/${encodeName(name)}/${action}`;
  const options =
    action === "start"
      ? {
          method: "POST",
          body: JSON.stringify(await savedStartRequest(name)),
        }
      : { method: action === "remove" ? "DELETE" : "POST" };

  await api(path, options);
  showToast(`${name}: ${action}`);
  await loadProcesses();
}

function detailRow(label, value) {
  const hasValue = value !== undefined && value !== null && String(value) !== "";
  return `
    <div class="detail-label">${escapeHtml(label)}</div>
    <div class="detail-value${hasValue ? "" : " empty-value"}">${escapeHtml(hasValue ? value : "-")}</div>`;
}

function renderDetails(proc) {
  selectedProcess = proc;
  detailsTitle.textContent = `启动配置 / ${proc.name}`;
  copyConfigBtn.disabled = false;

  const args = (proc.args || []).length > 0 ? (proc.args || []).join("\n") : "";
  const env = envLines(proc.env).join("\n");
  detailsBody.className = "details-grid";
  detailsBody.innerHTML = [
    detailRow("完整命令", commandLine(proc)),
    detailRow("可复用命令", formatStartCommand(proc)),
    detailRow("工作目录", proc.cwd),
    detailRow("程序", proc.command),
    detailRow("参数", args),
    detailRow("环境变量", env),
    detailRow("日志文件", proc.log_file),
    detailRow("启动时间", proc.start_time ? new Date(proc.start_time).toLocaleString() : ""),
    detailRow("停止时间", proc.stop_time ? new Date(proc.stop_time).toLocaleString() : ""),
  ].join("");
}

async function savedStartRequest(name) {
  const proc = await api(`/api/processes/${encodeName(name)}`);
  return {
    name: proc.name,
    command: proc.command,
    args: proc.args || [],
    cwd: proc.cwd || "",
    env: proc.env || {},
  };
}

function attachLogs(name) {
  selectedName = name;
  logTitle.textContent = `日志 / ${name}`;
  logs.innerHTML = "";

  if (stream) {
    stream.close();
  }
  stream = new EventSource(`/api/processes/${encodeName(name)}/logs/stream?tail=120`);
  stream.onmessage = (event) => {
    appendLogLine(event.data);
  };
  stream.onerror = () => {
    showToast(`${name}: 日志连接断开`);
  };
}

function parseArgs(input) {
  const args = [];
  const pattern = /"([^"]*)"|'([^']*)'|[^\s]+/g;
  let match;
  while ((match = pattern.exec(input || ""))) {
    args.push(match[1] ?? match[2] ?? match[0]);
  }
  return args;
}

function parseEnv(input) {
  const env = {};
  for (const line of (input || "").split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const idx = trimmed.indexOf("=");
    if (idx <= 0) continue;
    env[trimmed.slice(0, idx)] = trimmed.slice(idx + 1);
  }
  return env;
}

startForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = new FormData(startForm);
  const request = {
    name: String(form.get("name") || "").trim(),
    command: String(form.get("command") || "").trim(),
    args: parseArgs(String(form.get("args") || "")),
    cwd: String(form.get("cwd") || "").trim(),
    env: parseEnv(String(form.get("env") || "")),
  };

  try {
    await api("/api/processes/start", {
      method: "POST",
      body: JSON.stringify(request),
    });
    showToast(`${request.name}: started`);
    startForm.reset();
    await loadProcesses();
    attachLogs(request.name);
  } catch (error) {
    showToast(error.message);
  }
});

rows.addEventListener("click", async (event) => {
  const button = event.target.closest("button[data-action]");
  if (!button) return;
  const row = button.closest("tr[data-name]");
  const name = row?.dataset.name;
  if (!name) return;

  try {
    await processAction(name, button.dataset.action);
  } catch (error) {
    showToast(error.message);
  }
});

refreshBtn.addEventListener("click", loadProcesses);
pickComposeBtn.addEventListener("click", async () => {
  try {
    const result = await api("/api/dialog/compose-file", { method: "POST" });
    if (result?.file) {
      composeFile.value = result.file;
      await loadCompose();
    }
  } catch (error) {
    showToast(error.message);
  }
});
loadComposeBtn.addEventListener("click", async () => {
  try {
    await loadCompose();
  } catch (error) {
    showToast(error.message);
  }
});
composeUpBtn.addEventListener("click", async () => {
  try {
    await composeAction("up");
  } catch (error) {
    showToast(error.message);
  }
});
composeDownBtn.addEventListener("click", async () => {
  try {
    await composeAction("down");
  } catch (error) {
    showToast(error.message);
  }
});
composeCheckAll.addEventListener("change", () => {
  for (const checkbox of composeRows.querySelectorAll(".compose-check")) {
    checkbox.checked = composeCheckAll.checked;
  }
});
composeRows.addEventListener("click", (event) => {
  const button = event.target.closest("button[data-compose-action]");
  if (!button || !composeState) return;
  const row = button.closest("tr[data-service]");
  const service = composeState.services.find((item) => item.name === row?.dataset.service);
  if (!service) return;

  const proc = composeServiceAsProcess(service);
  if (button.dataset.composeAction === "details") {
    renderDetails(proc);
  } else {
    attachLogs(proc.name);
  }
});
copyConfigBtn.addEventListener("click", async () => {
  if (!selectedProcess) return;
  const text = configText(selectedProcess);
  try {
    await navigator.clipboard.writeText(text);
    showToast(`${selectedProcess.name}: 配置已复制`);
  } catch {
    showToast("浏览器不允许直接复制，请手动选中详情内容");
  }
});
clearLogBtn.addEventListener("click", () => {
  logs.innerHTML = "";
  if (selectedName) {
    logTitle.textContent = `日志 / ${selectedName}`;
  }
});

loadProcesses();
setInterval(loadProcesses, 3000);
