let pendingCode = "";
const seen = new Set();
const account = () => document.getElementById("account").value.trim();
const token = () => document.getElementById("token").value.trim();
const log = (text) => {
  const div = document.createElement("div");
  div.textContent = text;
  document.getElementById("im-log").prepend(div);
};

async function refreshStatus() {
  const id = account();
  if (!id) return;
  const res = await fetch(`/im/v1/bind/status?accountId=${encodeURIComponent(id)}`);
  const body = await res.json().catch(() => ({}));
  const bound = body.data?.bound;
  const status = bound ? `已绑定：${body.data.userId || ""}` : "未绑定";
  document.getElementById("bind-status").textContent = `状态：${status}`;
}

document.getElementById("account").addEventListener("change", refreshStatus);
setInterval(refreshStatus, 2000);

document.getElementById("bind-start-btn").addEventListener("click", async () => {
  const res = await fetch("/im/v1/bind/start", {
    method: "POST",
    headers: {"Content-Type": "application/json", "Authorization": "Bearer " + token()},
    body: JSON.stringify({accountId: account(), userId: "alice"})
  });
  const body = await res.json();
  pendingCode = body.data?.code || "";
  document.getElementById("bind-info").textContent = JSON.stringify(body, null, 2);
});

document.getElementById("bind-confirm-btn").addEventListener("click", async () => {
  if (!pendingCode) return log("请先发起绑定");
  const res = await fetch("/im/v1/bind/confirm", {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify({accountId: account(), code: pendingCode})
  });
  log(await res.text());
});

document.getElementById("im-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const content = document.getElementById("im-message").value.trim();
  if (!content) return;
  document.getElementById("im-message").value = "";
  const res = await fetch("/im/v1/send", {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify({accountId: account(), content})
  });
  const body = await res.json().catch(() => ({}));
  if (body.error?.code === "IM_NOT_BOUND") {
    log("账号未绑定，请先点“发起绑定”，再点“扫描并确认”");
    return;
  }
  log(body.error?.message || (body.data?.status ? "已发送" : JSON.stringify(body)));
});

async function poll() {
  const id = account();
  if (!id) return;
  const res = await fetch(`/im/v1/messages?accountId=${encodeURIComponent(id)}`);
  const body = await res.json();
  const data = body.data || {};
  for (const m of data.messages || []) {
    if (!seen.has(m.messageId)) {
      seen.add(m.messageId);
      log(`[${m.direction}] ${m.content}`);
    }
  }
}

setInterval(poll, 2000);
