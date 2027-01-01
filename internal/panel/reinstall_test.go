package panel

import (
	"testing"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/store"
)

// The files of a server came from elsewhere and nobody knows their version. To
// install "latest" over them would convert the world without anybody asking.
func TestReinstallWithUnknownVersion(t *testing.T) {
	e := start(t, true)
	req := generic("Old home")
	req.TemplateID, req.Limits.MemoryMB, req.Variables = "minecraft-paper", 1024, map[string]string{"EULA": "true"}
	var d api.ServerDetail
	e.admin.must(201, "POST", "/api/servers", req, &d)
	offline := func() {
		t.Helper()
		e.eventually("installed", func() bool { return e.state(d.ID) == "offline" })
	}
	offline()
	path := "/api/servers/" + d.ID
	forget := func(version string) {
		t.Helper()
		if _, err := e.p.st.UpdateServer(t.Context(), d.ID, nil, store.Place{Admin: true}, func(s *store.Server) error {
			s.Variables["VERSION"], s.UnknownVersion = version, "VERSION"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	is := func(version, unknown string) {
		t.Helper()
		var now api.ServerDetail
		e.admin.must(200, "GET", path, nil, &now)
		if now.Variables["VERSION"] != version || now.UnknownVersion != unknown {
			t.Errorf("set to %q, unknown %q; want %q, %q", now.Variables["VERSION"], now.UnknownVersion, version, unknown)
		}
	}

	// A server whose version is known is installed again as ever.
	e.admin.must(202, "POST", path+"/reinstall", api.ReinstallRequest{}, nil)
	offline()
	e.admin.must(400, "POST", path+"/reinstall", api.ReinstallRequest{Version: "1.21.11"}, nil)
	is("latest", "")

	forget("latest")
	if err := e.admin.must(409, "POST", path+"/reinstall", api.ReinstallRequest{}, nil); err.Code != "version_unknown" {
		t.Errorf("%+v", err)
	}
	for _, bad := range []api.ReinstallRequest{{Version: "latest"}, {Version: "1.21.11; rm -rf /"}, {Version: "1.21.11", Wipe: true}, {Version: "1.21.11", AcceptUpdate: true}} {
		if err := e.admin.must(400, "POST", path+"/reinstall", bad, nil); err.Fields["version"] == "" {
			t.Errorf("%+v: %+v", bad, err)
		}
	}
	// Other settings say nothing about it, nor does repeating this one.
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Variables: map[string]string{"MOTD": "Hello", "VERSION": "latest"}}, nil)
	is("latest", "VERSION")

	// It is one or the other: say which one it is …
	e.admin.must(202, "POST", path+"/reinstall", api.ReinstallRequest{Version: "1.21.11"}, nil)
	offline()
	is("1.21.11", "")
	if got := e.node.spec(d.ID).Variables["VERSION"]; got != "1.21.11" {
		t.Errorf("the node installed %q", got)
	}
	// … also when that is what the old panel said …
	forget("1.20.4")
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Variables: map[string]string{"VERSION": "1.20.4"}}, nil)
	is("1.20.4", "VERSION")
	e.admin.must(202, "POST", path+"/reinstall", api.ReinstallRequest{Version: "1.20.4"}, nil)
	offline()
	is("1.20.4", "")
	// … or in the settings …
	forget("latest")
	e.admin.must(200, "PATCH", path, api.UpdateServerRequest{Variables: map[string]string{"VERSION": "1.21.4"}}, nil)
	is("1.21.4", "")
	// … or take the update.
	forget("latest")
	e.node.refuseInstall.Store(true)
	e.admin.must(502, "POST", path+"/reinstall", api.ReinstallRequest{AcceptUpdate: true}, nil)
	is("latest", "VERSION") // nothing happened
	e.node.refuseInstall.Store(false)
	e.admin.must(202, "POST", path+"/reinstall", api.ReinstallRequest{AcceptUpdate: true}, nil)
	offline()
	is("latest", "")

	// Without files there is no world to convert.
	forget("latest")
	e.admin.must(202, "POST", path+"/reinstall", api.ReinstallRequest{Wipe: true}, nil)
	offline()
	is("latest", "")
}
