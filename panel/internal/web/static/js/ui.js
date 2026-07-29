// Small DOM helpers. No virtual DOM, no templating engine — just building
// elements directly and setting textContent so nothing user-supplied (server
// names, file paths, webhook URLs) can be interpreted as markup.

function el(tag, attrs, children) {
  const node = document.createElement(tag);
  attrs = attrs || {};
  for (const k in attrs) {
    const v = attrs[k];
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") node.className = v;
    else if (k === "text") node.textContent = v;
    else if (k.startsWith("on") && typeof v === "function") node.addEventListener(k.slice(2), v);
    else if (k === "html") node.innerHTML = v; // only used with static, non-user strings
    else node.setAttribute(k, v);
  }
  (children || []).forEach((c) => {
    if (c === null || c === undefined) return;
    node.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
  });
  return node;
}

function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }

function mount(node, ...children) { clear(node); children.forEach((c) => c && node.appendChild(c)); return node; }

function toast(message, kind) {
  const box = document.getElementById("toasts");
  const t = el("div", { class: "toast" + (kind ? " " + kind : "") }, [message]);
  box.appendChild(t);
  setTimeout(() => t.remove(), 4000);
}

function errToast(err) {
  toast(err instanceof Error ? err.message : String(err), "err");
}

let modalStack = 0;
function openModal(title, bodyNode, footerNodes) {
  const bg = el("div", { class: "overlay-bg" });
  const close = () => bg.remove();
  const modal = el("div", { class: "modal" }, [
    el("div", { class: "modal-header" }, [
      el("h2", { text: title }),
      el("span", { class: "modal-close", text: "×", onclick: close }),
    ]),
    el("div", { class: "modal-body" }, [bodyNode]),
    footerNodes ? el("div", { class: "modal-footer" }, footerNodes) : null,
  ]);
  bg.appendChild(modal);
  bg.addEventListener("click", (e) => { if (e.target === bg) close(); });
  document.body.appendChild(bg);
  return close;
}

function confirmModal(message, onConfirm) {
  const close = openModal("Confirm", el("p", { text: message, class: "muted" }), [
    el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
    el("button", {
      class: "btn danger",
      text: "Confirm",
      onclick: () => { close(); onConfirm(); },
    }),
  ]);
}

function relTime(iso) {
  if (!iso) return "never";
  const then = new Date(iso.replace(" ", "T") + (iso.endsWith("Z") ? "" : "Z"));
  const secs = Math.floor((Date.now() - then.getTime()) / 1000);
  if (isNaN(secs)) return iso;
  if (secs < 5) return "just now";
  if (secs < 60) return secs + "s ago";
  if (secs < 3600) return Math.floor(secs / 60) + "m ago";
  if (secs < 86400) return Math.floor(secs / 3600) + "h ago";
  return Math.floor(secs / 86400) + "d ago";
}

function nodeHealthy(iso) {
  if (!iso) return false;
  const then = new Date(iso.replace(" ", "T") + (iso.endsWith("Z") ? "" : "Z"));
  return (Date.now() - then.getTime()) / 1000 < 60;
}

function badge(kind, text) {
  return el("span", { class: "badge " + kind }, [el("span", { class: "d" }), text]);
}

function statusBadge(status) {
  if (status === "running") return badge("on", "running");
  if (status === "stopped") return badge("off", "stopped");
  return badge("warn", status || "unknown");
}

function roleBadge(role) {
  if (role === "admin") return badge("on", "admin");
  if (role === "operator") return badge("warn", "operator");
  return badge("off", "viewer");
}

function field(labelText, inputNode) {
  return el("div", { class: "field" }, [el("label", { text: labelText }), inputNode]);
}

function input(attrs) { return el("input", attrs || {}); }

function copyBox(value) {
  return el("div", { class: "copybox" }, [
    el("span", { text: value }),
    el("button", {
      class: "btn sm",
      text: "Copy",
      onclick: (e) => {
        navigator.clipboard.writeText(value);
        e.target.textContent = "Copied";
        setTimeout(() => (e.target.textContent = "Copy"), 1200);
      },
    }),
  ]);
}
