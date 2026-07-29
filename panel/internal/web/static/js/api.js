// Thin fetch wrapper around the panel REST API. No framework, no build step.
const API = {
  base: "/api/v1",
  token: localStorage.getItem("gp_token") || null,

  setToken(t) {
    this.token = t;
    if (t) localStorage.setItem("gp_token", t);
    else localStorage.removeItem("gp_token");
  },

  async req(method, path, body, opts) {
    opts = opts || {};
    const headers = {};
    if (this.token) headers["Authorization"] = "Bearer " + this.token;
    const init = { method, headers };
    if (body !== undefined && body !== null) {
      if (opts.raw) {
        init.body = body;
      } else {
        headers["Content-Type"] = "application/json";
        init.body = JSON.stringify(body);
      }
    }
    let res;
    try {
      res = await fetch(this.base + path, init);
    } catch (e) {
      throw new ApiError(0, "network error: " + e.message);
    }
    if (res.status === 401 && path !== "/auth/login") {
      this.setToken(null);
      location.hash = "#/login";
    }
    const ct = res.headers.get("content-type") || "";
    const isJSON = ct.includes("application/json");
    if (!res.ok) {
      let msg = res.statusText;
      if (isJSON) {
        try { msg = (await res.json()).error || msg; } catch (_) {}
      }
      throw new ApiError(res.status, msg);
    }
    if (opts.text) return res.text();
    if (opts.blob) return res.blob();
    if (res.status === 204) return null;
    return isJSON ? res.json() : res.text();
  },

  get(path) { return this.req("GET", path); },
  post(path, body) { return this.req("POST", path, body || {}); },
  put(path, body, opts) { return this.req("PUT", path, body, opts); },
  del(path) { return this.req("DELETE", path); },
};

class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

const Auth = {
  login(email, password) { return API.post("/auth/login", { email, password }); },
  logout() { return API.post("/auth/logout"); },
  me() { return API.get("/auth/me"); },
  register(email, password) { return API.post("/auth/register", { email, password }); },
  listUsers() { return API.get("/auth/users"); },
  invite(email, password, role) { return API.post("/auth/users", { email, password, role }); },
};

const Nodes = {
  list() { return API.get("/nodes"); },
  register(body) { return API.post("/nodes", body); },
};

const Servers = {
  list(nodeId) { return API.get(`/nodes/${nodeId}/servers`); },
  get(nodeId, id) { return API.get(`/nodes/${nodeId}/servers/${id}`); },
  create(nodeId, body) { return API.post(`/nodes/${nodeId}/servers`, body); },
  schedule(body) { return API.post("/servers", body); },
  start(nodeId, id) { return API.post(`/nodes/${nodeId}/servers/${id}/start`); },
  stop(nodeId, id) { return API.post(`/nodes/${nodeId}/servers/${id}/stop`); },
  restart(nodeId, id) { return API.post(`/nodes/${nodeId}/servers/${id}/restart`); },
};

const Files = {
  list(nodeId, id, path) { return API.get(`/nodes/${nodeId}/servers/${id}/files?path=${encodeURIComponent(path || "/")}`); },
  read(nodeId, id, path) { return API.req("GET", `/nodes/${nodeId}/servers/${id}/files/content?path=${encodeURIComponent(path)}`, null, { text: true }); },
  write(nodeId, id, path, content) { return API.req("PUT", `/nodes/${nodeId}/servers/${id}/files/content?path=${encodeURIComponent(path)}`, content, { raw: true }); },
  del(nodeId, id, path) { return API.req("DELETE", `/nodes/${nodeId}/servers/${id}/files?path=${encodeURIComponent(path)}`); },
  mkdir(nodeId, id, path) { return API.req("POST", `/nodes/${nodeId}/servers/${id}/files/mkdir?path=${encodeURIComponent(path)}`); },
  upload(nodeId, id, path, arrayBuffer) { return API.req("PUT", `/nodes/${nodeId}/servers/${id}/files/content?path=${encodeURIComponent(path)}`, arrayBuffer, { raw: true }); },
  unzip(nodeId, id, path, dest) {
    const q = dest ? `path=${encodeURIComponent(path)}&dest=${encodeURIComponent(dest)}` : `path=${encodeURIComponent(path)}`;
    return API.req("POST", `/nodes/${nodeId}/servers/${id}/files/unzip?${q}`);
  },
};

const Plugins = {
  list() { return API.get("/plugins"); },
  create(body) { return API.post("/plugins", body); },
  del(id) { return API.del(`/plugins/${id}`); },
};

function consoleWSURL(nodeId, serverId) {
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${location.host}/api/v1/nodes/${nodeId}/servers/${serverId}/console?token=${encodeURIComponent(API.token)}`;
}
