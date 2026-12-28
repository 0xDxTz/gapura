package panel

import (
	"net"
	"os"
	"strconv"
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/0xDxTz/game-panel/internal/api"
)

// The parts together: see internal/panel/databases for the details.
func TestDatabasesOfADeletedServerGo(t *testing.T) {
	dsn := os.Getenv("GAPURA_TEST_MYSQL")
	if dsn == "" {
		t.Skip("GAPURA_TEST_MYSQL is not set")
	}
	c, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(c.Addr)
	n, _ := strconv.Atoi(port)
	e := start(t, true)
	e.admin.must(201, "POST", "/api/database-hosts", api.SaveDatabaseHostRequest{Name: "Main", Host: host, Port: n, Username: c.User, Password: c.Passwd}, nil)
	user, u := e.user("ayu", api.Quota{Servers: 1, Databases: 1})
	d := e.server(user, "s")
	path := "/api/servers/" + d.ID
	var db api.Database
	user.must(201, "POST", path+"/databases", api.CreateDatabaseRequest{Name: "world"}, &db)
	user.must(403, "POST", path+"/databases", api.CreateDatabaseRequest{Name: "more"}, nil)
	if e.admin.must(200, "GET", "/api/users/"+u.ID, nil, &u); u.Usage.Databases != 1 {
		t.Errorf("%+v", u.Usage)
	}
	user.must(204, "DELETE", path, nil, nil)
	e.eventually("database dropped", func() bool {
		var hosts []api.DatabaseHost
		e.admin.must(200, "GET", "/api/database-hosts", nil, &hosts)
		return hosts[0].Databases == 0 && hosts[0].Leftover == 0
	})
}
