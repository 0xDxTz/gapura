// One render function per route. Plain DOM building via ui.js helpers —
// no virtual DOM. activeConsoleSocket is closed by the router on navigation
// so leaving the server detail page doesn't leak an open WebSocket.
let activeConsoleSocket = null;

function closeActiveSocket() {
  if (activeConsoleSocket) {
    try { activeConsoleSocket.close(); } catch (_) {}
    activeConsoleSocket = null;
  }
}

function loading(content) {
  mount(content, el("div", { class: "center-msg", text: "Loading…" }));
}

// ---------- login ----------

function viewLogin(root) {
  const err = el("div", { class: "error-text" });
  const emailIn = input({ type: "email", placeholder: "admin@example.com", autofocus: true });
  const passIn = input({ type: "password", placeholder: "••••••••" });

  const submit = async (e) => {
    e.preventDefault();
    clear(err);
    try {
      const { token } = await Auth.login(emailIn.value.trim(), passIn.value);
      API.setToken(token);
      location.hash = "#/dashboard";
    } catch (ex) {
      err.textContent = ex.message || "login failed";
    }
  };

  const form = el("form", { onsubmit: submit }, [
    field("Email", emailIn),
    field("Password", passIn),
    el("button", { class: "btn primary", type: "submit", text: "Sign in", style: "width:100%" }),
    err,
  ]);

  mount(
    root,
    el("div", { class: "login-shell" }, [
      el("div", { class: "login-box" }, [
        el("div", { class: "brand" }, ["game", el("span", { class: "dot", text: "-" }), "panel"]),
        el("div", { class: "card" }, [el("div", { class: "card-body" }, [form])]),
      ]),
    ])
  );
  emailIn.focus();
}

// ---------- shell ----------

const NAV = [
  { key: "dashboard", label: "Dashboard" },
  { key: "nodes", label: "Nodes" },
  { key: "servers", label: "Servers" },
  { key: "plugins", label: "Plugins", adminOnly: true },
  { key: "users", label: "Users", adminOnly: true },
];

function renderShell(user, activeKey) {
  const nav = el(
    "div",
    {},
    NAV.filter((n) => !n.adminOnly || user.role === "admin").map((n) =>
      el("div", {
        class: "nav-link" + (n.key === activeKey ? " active" : ""),
        text: n.label,
        onclick: () => (location.hash = "#/" + n.key),
      })
    )
  );

  const content = el("div", { class: "content" });

  mount(
    document.getElementById("app"),
    el("div", { class: "sidebar" }, [
      el("div", { class: "brand" }, ["game", el("span", { class: "dot", text: "-" }), "panel"]),
      nav,
      el("div", { class: "sidebar-footer" }, [
        el("div", { class: "who mono", text: user.email }),
        el("div", { class: "faint", text: user.role }),
        el("div", { style: "margin-top:10px" }, [
          el("button", {
            class: "btn sm",
            text: "Log out",
            onclick: async () => {
              try { await Auth.logout(); } catch (_) {}
              API.setToken(null);
              location.hash = "#/login";
            },
          }),
        ]),
      ]),
    ]),
    el("div", { class: "main" }, [content])
  );

  return content;
}

// ---------- dashboard ----------

async function viewDashboard(content, user) {
  loading(content);
  let nodes = [];
  try { nodes = await Nodes.list(); } catch (ex) { errToast(ex); nodes = []; }

  let servers = [];
  await Promise.all(
    nodes.map(async (n) => {
      try {
        const list = await Servers.list(n.id);
        list.forEach((s) => servers.push({ ...s, nodeId: n.id, nodeName: n.name }));
      } catch (_) {}
    })
  );

  const healthy = nodes.filter((n) => nodeHealthy(n.last_heartbeat_at)).length;
  const running = servers.filter((s) => s.status === "running").length;

  const statGrid = el("div", { class: "stat-grid" }, [
    stat(nodes.length, "Nodes"),
    stat(healthy, "Healthy nodes"),
    stat(servers.length, "Servers"),
    stat(running, "Running"),
  ]);

  const recentServers = el("div", { class: "card" }, [
    el("div", { class: "card-header" }, [
      el("h2", { text: "Servers" }),
      el("button", { class: "btn sm", text: "View all", onclick: () => (location.hash = "#/servers") }),
    ]),
    serverTable(servers.slice(0, 8), user),
  ]);

  mount(content, header("Dashboard"), statGrid, recentServers);
}

function stat(n, label) {
  return el("div", { class: "stat" }, [el("div", { class: "n", text: String(n) }), el("div", { class: "l", text: label })]);
}

function header(title, right) {
  return el("div", { style: "display:flex;justify-content:space-between;align-items:center;margin-bottom:16px" }, [
    el("h1", { style: "font-size:18px;margin:0", text: title }),
    right || null,
  ]);
}

// ---------- nodes ----------

async function viewNodes(content, user) {
  loading(content);
  let nodes = [];
  try { nodes = await Nodes.list(); } catch (ex) { errToast(ex); }

  const canManage = user.role !== "viewer";

  const table = el("table", {}, [
    el("thead", {}, [el("tr", {}, ["Name", "Address", "Capacity", "Heartbeat", "Status"].map((h) => el("th", { text: h })))]),
    el(
      "tbody",
      {},
      nodes.length
        ? nodes.map((n) =>
            el("tr", {}, [
              el("td", { class: "mono", text: n.name }),
              el("td", { class: "mono", text: n.address }),
              el("td", { text: n.capacity_mb ? n.capacity_mb + " MB" : "unlimited" }),
              el("td", { class: "muted", text: relTime(n.last_heartbeat_at) }),
              el("td", {}, [nodeHealthy(n.last_heartbeat_at) ? badge("on", "healthy") : badge("err", "down")]),
            ])
          )
        : [el("tr", { class: "empty-row" }, [el("td", { colspan: "5", text: "No nodes registered yet." })])]
    ),
  ]);

  mount(
    content,
    header("Nodes", canManage ? el("button", { class: "btn primary", text: "Register node", onclick: () => registerNodeModal() }) : null),
    el("div", { class: "card" }, [table])
  );
}

function registerNodeModal() {
  const nameIn = input({ placeholder: "node-1" });
  const addrIn = input({ placeholder: "127.0.0.1:8081" });
  const capIn = input({ type: "number", placeholder: "0 = unlimited" });
  const err = el("div", { class: "error-text" });

  const body = el("div", {}, [
    field("Name", nameIn),
    field("Address", addrIn),
    field("Capacity (MB)", capIn),
    el("p", { class: "hint", text: "Address is host:agent-port, e.g. 127.0.0.1:8081." }),
    err,
  ]);

  const close = openModal("Register node", body, [
    el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
    el("button", {
      class: "btn primary",
      text: "Register",
      onclick: async () => {
        try {
          const res = await Nodes.register({ name: nameIn.value.trim(), address: addrIn.value.trim(), capacity_mb: Number(capIn.value) || 0 });
          close();
          showNodeToken(res);
          viewNodes(document.querySelector(".content"), window.__gp_user);
        } catch (ex) { err.textContent = ex.message; }
      },
    }),
  ]);
}

function showNodeToken(res) {
  let close;
  const body = el("div", {}, [
    el("p", { class: "muted", text: "Save this token now — it won't be shown again. Start the agent with it:" }),
    copyBox(res.token),
    el("p", { class: "hint mono", style: "margin-top:10px", text: `AGENT_NODE_ID=${res.id} AGENT_NODE_TOKEN=${res.token} make run-agent` }),
  ]);
  close = openModal("Node registered", body, [el("button", { class: "btn primary", text: "Done", onclick: () => close() })]);
}

// ---------- servers (all) ----------

async function viewServers(content, user) {
  loading(content);
  let nodes = [];
  try { nodes = await Nodes.list(); } catch (ex) { errToast(ex); }

  let servers = [];
  await Promise.all(
    nodes.map(async (n) => {
      try {
        const list = await Servers.list(n.id);
        list.forEach((s) => servers.push({ ...s, nodeId: n.id, nodeName: n.name }));
      } catch (_) {}
    })
  );

  const canManage = user.role !== "viewer";

  mount(
    content,
    header("Servers", canManage ? el("button", { class: "btn primary", text: "Create server", onclick: () => createServerModal(nodes) }) : null),
    el("div", { class: "card" }, [serverTable(servers, user)])
  );
}

function serverTable(servers, user) {
  return el("table", {}, [
    el("thead", {}, [el("tr", {}, ["Name", "ID", "Node", "Status", ""].map((h) => el("th", { text: h })))]),
    el(
      "tbody",
      {},
      servers.length
        ? servers.map((s) =>
            el("tr", { class: "clickable", onclick: () => (location.hash = `#/servers/${s.nodeId}/${s.id}`) }, [
              el("td", { text: s.name }),
              el("td", { class: "mono faint", text: s.id }),
              el("td", { class: "muted", text: s.nodeName }),
              el("td", {}, [statusBadge(s.status)]),
              el("td", { class: "mono faint", text: s.pid ? "pid " + s.pid : "" }),
            ])
          )
        : [el("tr", { class: "empty-row" }, [el("td", { colspan: "5", text: "No servers yet." })])]
    ),
  ]);
}

function createServerModal(nodes) {
  const idIn = input({ placeholder: "srv1" });
  const nameIn = input({ placeholder: "My Server" });
  const cmdIn = input({ placeholder: "java -jar server.jar nogui" });
  const memIn = input({ type: "number", placeholder: "0 = unlimited" });
  const workdirIn = input({ placeholder: "(optional, defaults to data/<id>)" });
  const nodeSel = el(
    "select",
    {},
    [el("option", { value: "auto", text: "Auto (let scheduler pick)" })].concat(
      nodes.map((n) => el("option", { value: String(n.id), text: n.name }))
    )
  );
  const err = el("div", { class: "error-text" });

  const body = el("div", {}, [
    field("Server ID", idIn),
    field("Name", nameIn),
    field("Node", nodeSel),
    field("Command", cmdIn),
    el("div", { class: "field-row" }, [field("Memory (MB)", memIn), field("Working dir", workdirIn)]),
    err,
  ]);

  const close = openModal("Create server", body, [
    el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
    el("button", {
      class: "btn primary",
      text: "Create",
      onclick: async () => {
        const command = cmdIn.value.trim().split(/\s+/).filter(Boolean);
        if (!idIn.value.trim() || !nameIn.value.trim() || !command.length) {
          err.textContent = "id, name and command are required";
          return;
        }
        const reqBody = {
          id: idIn.value.trim(),
          name: nameIn.value.trim(),
          command,
          memory_mb: Number(memIn.value) || 0,
          workdir: workdirIn.value.trim() || undefined,
        };
        try {
          if (nodeSel.value === "auto") {
            await Servers.schedule(reqBody);
          } else {
            await Servers.create(nodeSel.value, reqBody);
          }
          close();
          toast("Server created", "ok");
          location.hash = "#/servers";
          viewServers(document.querySelector(".content"), window.__gp_user);
        } catch (ex) { err.textContent = ex.message; }
      },
    }),
  ]);
}

// ---------- server detail ----------

async function viewServerDetail(content, user, nodeId, serverId, tab) {
  tab = tab || "console";
  loading(content);
  let s;
  try { s = await Servers.get(nodeId, serverId); } catch (ex) { errToast(ex); mount(content, el("div", { class: "center-msg", text: "Server not found." })); return; }

  const canManage = user.role !== "viewer";
  const statusEl = el("span", {}, [statusBadge(s.status)]);

  const doAction = async (fn, label) => {
    try {
      await fn(nodeId, serverId);
      toast(label + " sent", "ok");
      setTimeout(() => viewServerDetail(content, user, nodeId, serverId, tab), 700);
    } catch (ex) { errToast(ex); }
  };

  const actions = canManage
    ? el("div", { class: "btn-row" }, [
        el("button", { class: "btn", text: "Start", onclick: () => doAction(Servers.start, "start") }),
        el("button", { class: "btn", text: "Stop", onclick: () => doAction(Servers.stop, "stop") }),
        el("button", { class: "btn", text: "Restart", onclick: () => doAction(Servers.restart, "restart") }),
      ])
    : null;

  const tabs = el("div", { class: "tabs" }, [
    el("div", { class: "tab" + (tab === "console" ? " active" : ""), text: "Console", onclick: () => (location.hash = `#/servers/${nodeId}/${serverId}/console`) }),
    el("div", { class: "tab" + (tab === "files" ? " active" : ""), text: "Files", onclick: () => (location.hash = `#/servers/${nodeId}/${serverId}/files`) }),
  ]);

  const body = el("div", {});
  mount(
    content,
    header(s.name, actions),
    el("div", { class: "muted mono", style: "margin-bottom:14px;font-size:12.5px" }, [`${serverId} · node ${nodeId}`, " ", statusEl]),
    tabs,
    body
  );

  if (tab === "files") renderFileManager(body, nodeId, serverId, canManage);
  else renderConsole(body, nodeId, serverId);
}

function renderConsole(body, nodeId, serverId) {
  closeActiveSocket();
  const box = el("div", { class: "console" });
  mount(body, box);
  const appendLine = (text, sys) => {
    const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
    box.appendChild(el("span", { class: "ln" + (sys ? " sys" : ""), text }));
    if (atBottom) box.scrollTop = box.scrollHeight;
  };
  appendLine("connecting…", true);

  let ws;
  try {
    ws = new WebSocket(consoleWSURL(nodeId, serverId));
  } catch (ex) {
    appendLine("failed to open console: " + ex.message, true);
    return;
  }
  activeConsoleSocket = ws;
  ws.onopen = () => appendLine("connected", true);
  ws.onmessage = (ev) => appendLine(ev.data);
  ws.onerror = () => appendLine("connection error", true);
  ws.onclose = () => appendLine("disconnected", true);
}

// ---------- files ----------

async function renderFileManager(body, nodeId, serverId, canManage) {
  let path = "/";
  await load();

  async function load() {
    let entries = [];
    try { entries = await Files.list(nodeId, serverId, path); } catch (ex) { errToast(ex); }
    renderList(entries);
  }

  function crumbs() {
    const parts = path.split("/").filter(Boolean);
    const links = [el("a", { text: "/", onclick: () => go("/") })];
    let acc = "";
    parts.forEach((p, i) => {
      acc += "/" + p;
      const target = acc;
      links.push(el("span", { class: "sep", text: "›" }));
      links.push(el("a", { text: p, onclick: () => go(target) }));
    });
    return el("div", { class: "breadcrumbs" }, links);
  }

  function go(p) { path = p; load(); }

  function renderList(entries) {
    entries.sort((a, b) => (a.is_dir === b.is_dir ? a.name.localeCompare(b.name) : a.is_dir ? -1 : 1));

    const fileInput = el("input", { type: "file", style: "display:none", onchange: (e) => uploadPicked(e.target.files) });
    const toolbar = canManage
      ? el("div", { class: "btn-row", style: "margin-bottom:12px" }, [
          el("button", { class: "btn sm", text: "New folder", onclick: () => promptMkdir() }),
          el("button", { class: "btn sm", text: "New file", onclick: () => promptNewFile() }),
          el("button", { class: "btn sm", text: "Upload", onclick: () => fileInput.click() }),
          fileInput,
        ])
      : null;

    const rows = entries.map((e) => {
      const full = (path.endsWith("/") ? path : path + "/") + e.name;
      const nameNode = e.is_dir
        ? el("a", { text: e.name, onclick: () => go(full) })
        : el("a", { text: e.name, onclick: () => openFileEditor(full) });
      const cells = [
        el("td", {}, [el("div", { class: "file-row" }, [el("span", { text: e.is_dir ? "📁" : "📄" }), nameNode])]),
        el("td", { class: "muted", text: e.is_dir ? "" : formatSize(e.size) }),
        el("td", { class: "muted", text: e.mod_time ? e.mod_time.replace("T", " ").replace("Z", "") : "" }),
      ];
      if (canManage) {
        const rowBtns = [];
        if (!e.is_dir && e.name.toLowerCase().endsWith(".zip")) {
          rowBtns.push(
            el("button", {
              class: "btn sm",
              text: "Extract",
              onclick: async (ev) => {
                ev.target.disabled = true;
                ev.target.textContent = "Extracting…";
                try {
                  await Files.unzip(nodeId, serverId, full, path);
                  toast(`Extracted ${e.name}`, "ok");
                  load();
                } catch (ex) { errToast(ex); ev.target.disabled = false; ev.target.textContent = "Extract"; }
              },
            })
          );
        }
        rowBtns.push(
          el("button", {
            class: "btn sm danger",
            text: "Delete",
            onclick: () => confirmModal(`Delete ${e.name}?`, async () => {
              try { await Files.del(nodeId, serverId, full); load(); } catch (ex) { errToast(ex); }
            }),
          })
        );
        cells.push(el("td", { class: "btn-row" }, rowBtns));
      }
      return el("tr", {}, cells);
    });

    const headers = ["Name", "Size", "Modified"];
    if (canManage) headers.push("");
    const table = el("table", {}, [
      el("thead", {}, [el("tr", {}, headers.map((h) => el("th", { text: h })))]),
      el("tbody", {}, rows.length ? rows : [el("tr", { class: "empty-row" }, [el("td", { colspan: String(headers.length), text: "Empty directory." })])]),
    ]);

    mount(body, crumbs(), toolbar, el("div", { class: "card" }, [table]));
  }

  function promptMkdir() {
    const nameIn = input({ placeholder: "folder-name" });
    const close = openModal("New folder", field("Name", nameIn), [
      el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
      el("button", {
        class: "btn primary", text: "Create",
        onclick: async () => {
          if (!nameIn.value.trim()) return;
          const full = (path.endsWith("/") ? path : path + "/") + nameIn.value.trim();
          try { await Files.mkdir(nodeId, serverId, full); close(); load(); } catch (ex) { errToast(ex); }
        },
      }),
    ]);
  }

  function promptNewFile() {
    const nameIn = input({ placeholder: "config.yml" });
    const close = openModal("New file", field("Name", nameIn), [
      el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
      el("button", {
        class: "btn primary", text: "Create",
        onclick: async () => {
          if (!nameIn.value.trim()) return;
          const full = (path.endsWith("/") ? path : path + "/") + nameIn.value.trim();
          try { await Files.write(nodeId, serverId, full, ""); close(); load(); openFileEditor(full); } catch (ex) { errToast(ex); }
        },
      }),
    ]);
  }

  async function uploadPicked(fileList) {
    const file = fileList && fileList[0];
    if (!file) return;
    const full = (path.endsWith("/") ? path : path + "/") + file.name;
    toast(`Uploading ${file.name}…`);
    try {
      const buf = await file.arrayBuffer();
      await Files.upload(nodeId, serverId, full, buf);
      toast(`Uploaded ${file.name}`, "ok");
      load();
    } catch (ex) { errToast(ex); }
  }

  async function openFileEditor(full) {
    let text = "";
    try { text = await Files.read(nodeId, serverId, full); } catch (ex) { errToast(ex); return; }
    const ta = el("textarea", { style: "width:100%;height:50vh" });
    ta.value = text;
    const err = el("div", { class: "error-text" });
    const close = openModal(full, el("div", {}, [ta, err]), [
      el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
      el("button", {
        class: "btn primary", text: "Save",
        onclick: async () => {
          try { await Files.write(nodeId, serverId, full, ta.value); close(); toast("Saved", "ok"); } catch (ex) { err.textContent = ex.message; }
        },
      }),
    ]);
  }
}

function formatSize(n) {
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
  return (n / 1024 / 1024).toFixed(1) + " MB";
}

// ---------- plugins ----------

async function viewPlugins(content, user) {
  loading(content);
  let plugins = [];
  try { plugins = await Plugins.list(); } catch (ex) { errToast(ex); }

  const table = el("table", {}, [
    el("thead", {}, [el("tr", {}, ["Name", "Webhook URL", "Events", "Status", ""].map((h) => el("th", { text: h })))]),
    el(
      "tbody",
      {},
      plugins.length
        ? plugins.map((p) =>
            el("tr", {}, [
              el("td", { text: p.name }),
              el("td", { class: "mono faint", text: p.webhook_url }),
              el("td", { class: "muted", text: (p.events || []).join(", ") }),
              el("td", {}, [p.enabled ? badge("on", "enabled") : badge("off", "disabled")]),
              el("td", {}, [
                el("button", {
                  class: "btn sm danger", text: "Delete",
                  onclick: () => confirmModal(`Delete plugin "${p.name}"?`, async () => {
                    try { await Plugins.del(p.id); viewPlugins(content, user); } catch (ex) { errToast(ex); }
                  }),
                }),
              ]),
            ])
          )
        : [el("tr", { class: "empty-row" }, [el("td", { colspan: "5", text: "No plugins registered." })])]
    ),
  ]);

  mount(
    content,
    header("Plugins", el("button", { class: "btn primary", text: "Add plugin", onclick: () => createPluginModal(content, user) })),
    el("p", { class: "hint", style: "margin-bottom:14px", text: "A plugin is any HTTP endpoint that verifies X-Signature-256 (HMAC-SHA256 over the raw body)." }),
    el("div", { class: "card" }, [table])
  );
}

const PLUGIN_EVENTS = ["*", "node.registered", "server.created", "server.started", "server.stopped"];

function createPluginModal(content, user) {
  const nameIn = input({ placeholder: "my-plugin" });
  const urlIn = input({ placeholder: "https://example.com/hook" });
  const err = el("div", { class: "error-text" });
  const checks = PLUGIN_EVENTS.map((ev) => {
    const cb = input({ type: "checkbox", value: ev });
    return { ev, cb, row: el("div", { class: "checkbox-row" }, [cb, el("span", { class: "mono", text: ev })]) };
  });

  const body = el("div", {}, [
    field("Name", nameIn),
    field("Webhook URL", urlIn),
    el("div", { class: "field" }, [el("label", { text: "Events" }), el("div", {}, checks.map((c) => c.row))]),
    err,
  ]);

  const close = openModal("Add plugin", body, [
    el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
    el("button", {
      class: "btn primary", text: "Create",
      onclick: async () => {
        const events = checks.filter((c) => c.cb.checked).map((c) => c.ev);
        if (!nameIn.value.trim() || !urlIn.value.trim() || !events.length) {
          err.textContent = "name, webhook_url and at least one event are required";
          return;
        }
        try {
          const res = await Plugins.create({ name: nameIn.value.trim(), webhook_url: urlIn.value.trim(), events });
          close();
          const b2 = el("div", {}, [
            el("p", { class: "muted", text: "Save this secret now — it won't be shown again. Verify X-Signature-256 with it." }),
            copyBox(res.secret),
          ]);
          const c2 = openModal("Plugin created", b2, [el("button", { class: "btn primary", text: "Done", onclick: () => c2() })]);
          viewPlugins(content, user);
        } catch (ex) { err.textContent = ex.message; }
      },
    }),
  ]);
}

// ---------- users ----------

async function viewUsers(content, user) {
  loading(content);
  let users = [];
  try { users = await Auth.listUsers(); } catch (ex) { errToast(ex); }

  const table = el("table", {}, [
    el("thead", {}, [el("tr", {}, ["Email", "Role", "Created"].map((h) => el("th", { text: h })))]),
    el(
      "tbody",
      {},
      users.length
        ? users.map((u) =>
            el("tr", {}, [el("td", { text: u.email }), el("td", {}, [roleBadge(u.role)]), el("td", { class: "muted", text: u.created_at })])
          )
        : [el("tr", { class: "empty-row" }, [el("td", { colspan: "3", text: "No users." })])]
    ),
  ]);

  mount(
    content,
    header("Users", el("button", { class: "btn primary", text: "Invite user", onclick: () => inviteUserModal(content, user) })),
    el("div", { class: "card" }, [table])
  );
}

function inviteUserModal(content, user) {
  const emailIn = input({ type: "email", placeholder: "new-user@example.com" });
  const passIn = input({ type: "password", placeholder: "min 8 chars" });
  const roleSel = el("select", {}, ["viewer", "operator", "admin"].map((r) => el("option", { value: r, text: r })));
  const err = el("div", { class: "error-text" });

  const close = openModal("Invite user", el("div", {}, [field("Email", emailIn), field("Password", passIn), field("Role", roleSel), err]), [
    el("button", { class: "btn", text: "Cancel", onclick: () => close() }),
    el("button", {
      class: "btn primary", text: "Invite",
      onclick: async () => {
        try {
          await Auth.invite(emailIn.value.trim(), passIn.value, roleSel.value);
          close();
          toast("User invited", "ok");
          viewUsers(content, user);
        } catch (ex) { err.textContent = ex.message; }
      },
    }),
  ]);
}
