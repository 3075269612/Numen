const state = {
  token: "",
  userId: "",
  operator: false,
  sessionId: "",
  roleId: "default"
};

const $ = (id) => document.getElementById(id);
const escapeHtml = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({
  "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
}[c]));

async function api(path, options = {}) {
  const headers = {"Authorization": "Bearer " + state.token, ...(options.headers || {})};
  const res = await fetch(path, {...options, headers});
  const data = await res.json().catch(() => ({}));
  return {res, data};
}

function showError(el, message) { el.textContent = message; }

window.addEventListener("error", (e) => {
  const el = document.getElementById("login-error");
  if (el) showError(el, "页面脚本错误: " + e.message);
});

$("login-btn").addEventListener("click", async () => {
  try {
    const token = $("token").value.trim();
    if (!token) {
      showError($("login-error"), "请输入访问令牌");
      return;
    }
    const res = await fetch("/v1/auth/login", {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({token})
    });
    const body = await res.json();
    if (!res.ok) {
      showError($("login-error"), body.error?.message || "登录失败");
      return;
    }
    const profile = body.data;
    state.token = token;
    state.userId = profile.userId;
    state.operator = !!profile.operator;
    state.sessionId = profile.defaultSessionId || "";
    state.roleId = profile.defaultRoleId || "default";
  const userLabel = $("user-label");
  if (userLabel) userLabel.textContent = profile.userId;
  const opsTab = $("ops-tab");
  if (opsTab) opsTab.classList.toggle("hidden", !state.operator);
    $("login-view").classList.add("hidden");
    $("workspace-view").classList.remove("hidden");
    await refreshAll();
  } catch (err) {
    showError($("login-error"), "登录失败: " + err.message);
  }
});

$("logout-btn").addEventListener("click", () => {
  location.reload();
});

document.querySelectorAll(".tab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".panel").forEach((p) => {
      p.classList.remove("active");
      p.classList.add("hidden");
    });
    btn.classList.add("active");
    const panel = $("panel-" + btn.dataset.tab);
    panel.classList.remove("hidden");
    panel.classList.add("active");
  });
});

async function refreshAll() {
  await Promise.all([
    loadSessions().catch(() => {}),
    loadRoles().catch(() => {}),
    loadApprovals().catch(() => {}),
    loadTrace().catch(() => {})
  ]);
}

async function loadSessions() {
  const {res, data} = await api("/v1/ui/sessions");
  if (!res.ok) return;
  const list = $("session-list");
  list.innerHTML = "";
  for (const s of data.data.sessions || []) {
    const li = document.createElement("li");
    li.textContent = s.sessionId;
    li.className = s.sessionId === state.sessionId ? "active" : "";
    li.addEventListener("click", () => {
      state.sessionId = s.sessionId;
      loadSessions();
      loadMessages();
      loadTrace();
    });
    list.appendChild(li);
  }
}

async function loadRoles() {
  const {res, data} = await api("/v1/ui/roles");
  if (!res.ok) return;
  const select = $("role-select");
  select.innerHTML = "";
  for (const role of data.data.roles || []) {
    const opt = document.createElement("option");
    opt.value = role.roleId;
    opt.textContent = `${role.roleId}${role.enabled ? "" : " (disabled)"}`;
    select.appendChild(opt);
  }
  select.value = state.roleId;
}

$("role-select").addEventListener("change", (e) => {
  state.roleId = e.target.value;
});

async function loadMessages() {
  if (!state.sessionId) return;
  const {res, data} = await api(`/v1/ui/sessions/${encodeURIComponent(state.sessionId)}/messages`);
  if (!res.ok) return;
  $("messages").innerHTML = "";
  for (const m of data.data.messages || []) appendMessage(m.role, m.content);
}

function appendMessage(role, content) {
  const div = document.createElement("div");
  div.className = "message " + (role === "user" ? "user" : "assistant");
  div.textContent = content || "";
  $("messages").appendChild(div);
  $("messages").scrollTop = $("messages").scrollHeight;
}

function appendEvent(text) {
  const div = document.createElement("div");
  div.className = "event-item";
  div.textContent = text;
  $("event-list").prepend(div);
}

$("new-session-btn").addEventListener("click", async () => {
  const {res, data} = await api("/v1/ui/sessions", {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify({roleId: state.roleId})
  });
  if (res.ok) {
    state.sessionId = data.data.sessionId;
    await refreshAll();
  }
});

$("chat-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const content = $("message").value.trim();
  if (!content || !state.sessionId) return;
  $("message").value = "";
  appendMessage("user", content);
  let assistantEl = null;
  let assistantText = "";
  const res = await fetch("/v1/ui/chat/stream", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Authorization": "Bearer " + state.token
    },
    body: JSON.stringify({sessionId: state.sessionId, roleId: state.roleId, content})
  });
  if (!res.ok || !res.body) return;
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  while (true) {
    const {done, value} = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, {stream: true});
    const events = buffer.split("\n\n");
    buffer = events.pop() || "";
    for (const raw of events) {
      const type = raw.split("\n")[0].replace("event: ", "");
      const dataLine = raw.split("\n").find((l) => l.startsWith("data: "));
      if (!dataLine) continue;
      let payload = {};
      try { payload = JSON.parse(dataLine.slice(6)); } catch { continue; }
      if (type === "text_delta") {
        assistantText += payload.text || "";
        if (!assistantEl) {
          assistantEl = document.createElement("div");
          assistantEl.className = "message assistant";
          $("messages").appendChild(assistantEl);
          $("messages").scrollTop = $("messages").scrollHeight;
        }
        assistantEl.textContent = assistantText;
      } else if (type === "tool_call") {
        appendEvent(`tool_call ${payload.name || ""}`);
      } else if (type === "tool_result") {
        appendEvent(`tool_result ${payload.toolName || ""} ${payload.status || ""}`);
      } else if (type === "trace") {
        appendEvent(`${payload.eventType || payload.action || ""}`);
      } else if (type === "done") {
        appendEvent("done");
      } else if (type === "error") {
        appendEvent("error " + (payload.message || ""));
      }
    }
  }
  await loadMessages();
});

$("memory-search-btn").addEventListener("click", async () => {
  const query = encodeURIComponent($("memory-query").value.trim() || "");
  const {res, data} = await api(`/v1/ui/memories?sessionId=${encodeURIComponent(state.sessionId)}&roleId=${encodeURIComponent(state.roleId)}&query=${query}`);
  if (!res.ok) return;
  const list = $("memory-list");
  list.innerHTML = "";
  for (const hit of data.data.hits || data.data.entries || []) {
    const div = document.createElement("div");
    div.className = "result-item";
    div.textContent = `${hit.memoryId || hit.id || ""} ${hit.content || ""}`;
    list.appendChild(div);
  }
});

async function loadSkills() {
  const {res, data} = await api("/v1/ui/skills");
  if (!res.ok) return;
  const list = $("skill-list");
  list.innerHTML = "";
  for (const skill of data.data.skills || []) {
    const div = document.createElement("div");
    div.className = "result-item";
    div.textContent = skill.skillId || skill.id || skill.name || "";
    div.addEventListener("click", async () => {
      const detail = await api(`/v1/ui/skills/${encodeURIComponent(div.textContent)}`);
      $("skill-detail").textContent = JSON.stringify(detail.data, null, 2);
    });
    list.appendChild(div);
  }
}

document.querySelector('[data-tab="skills"]').addEventListener("click", loadSkills);

async function loadApprovals() {
  const status = $("approval-status").value;
  const q = status ? `?status=${status}` : "";
  const {res, data} = await api("/v1/ui/approvals" + q);
  if (!res.ok) return;
  const list = $("approval-list");
  list.innerHTML = "";
  for (const a of data.data.approvals || []) {
    const div = document.createElement("div");
    div.className = "result-item";
    div.innerHTML = `<strong>${escapeHtml(a.approvalId)}</strong> ${escapeHtml(a.riskLevel || "")} ${escapeHtml(a.status || "")} entry=${escapeHtml(a.entry || "")}`;
    if (a.status === "pending") {
      const approve = document.createElement("button");
      approve.textContent = "批准";
      approve.addEventListener("click", () => decide(a.approvalId, "approve"));
      const reject = document.createElement("button");
      reject.textContent = "拒绝";
      reject.addEventListener("click", () => decide(a.approvalId, "reject"));
      div.append(approve, reject);
    }
    list.appendChild(div);
  }
}

async function decide(approvalId, action) {
  await api(`/v1/ui/approvals/${approvalId}/${action}`, {method: "POST"});
  await loadApprovals();
}

$("approval-refresh-btn").addEventListener("click", loadApprovals);

async function loadTrace() {
  if (!state.sessionId) return;
  const {res, data} = await api(`/v1/ui/sessions/${encodeURIComponent(state.sessionId)}/traces`);
  if (!res.ok) return;
  $("trace-list").textContent = JSON.stringify(data.data.traces || data.data.items || [], null, 2);
}

$("trace-session-btn").addEventListener("click", loadTrace);

async function opsGet(path) {
  const {res, data} = await api(path);
  $("ops-output").textContent = res.ok ? JSON.stringify(data.data, null, 2) : (data.error?.message || "失败");
}

$("ops-reports-btn").addEventListener("click", () => opsGet("/v1/ui/eval-reports"));
$("ops-executions-btn").addEventListener("click", () => opsGet("/v1/ui/tool-executions"));
$("ops-governance-btn").addEventListener("click", () => opsGet("/v1/ui/governance"));
