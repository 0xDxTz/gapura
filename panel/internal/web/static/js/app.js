// Hash-based router. No build step, no framework — direct navigation to any
// path is safe because the server always serves index.html and everything
// after "#" is resolved client-side.

function parseHash() {
  const h = location.hash.replace(/^#\/?/, "");
  return h.split("/").filter(Boolean);
}

async function route() {
  const parts = parseHash();
  const page = parts[0] || "dashboard";

  if (page === "login") {
    closeActiveSocket();
    viewLogin(document.getElementById("app"));
    return;
  }

  if (!API.token) {
    location.hash = "#/login";
    return;
  }

  let user = window.__gp_user;
  if (!user) {
    try {
      user = await Auth.me();
      window.__gp_user = user;
    } catch (_) {
      API.setToken(null);
      location.hash = "#/login";
      return;
    }
  }

  // Every navigation — including switching tabs within the same server's
  // detail view — closes any open console socket; renderConsole reopens
  // one if the new route is the console tab. Without this, switching from
  // Console to Files left the WebSocket connected in the background.
  closeActiveSocket();

  const content = renderShell(user, page);

  if (page === "dashboard") return viewDashboard(content, user);
  if (page === "nodes") return viewNodes(content, user);
  if (page === "servers" && parts.length >= 3) return viewServerDetail(content, user, parts[1], parts[2], parts[3]);
  if (page === "servers") return viewServers(content, user);
  if (page === "plugins") return viewPlugins(content, user);
  if (page === "users") return viewUsers(content, user);

  mount(content, el("div", { class: "center-msg", text: "Not found." }));
}

window.addEventListener("hashchange", route);
window.addEventListener("DOMContentLoaded", () => {
  if (!location.hash) location.hash = "#/dashboard";
  route();
});
