package api

import "time"

// ---------- inviting players ----------

// PortStatus is what a home router does for us, or for the ports of one server.
//
//	off         nobody allowed the node to ask the router
//	searching   not known yet
//	open        of a server: the router says that it passes the ports on
//	direct      the machine has a public address itself; there is nothing to open
//	none        no router that opens ports answered
//	offline     the router is not connected to the internet
//	cgnat       the provider shares one public address among many customers
//	double_nat  another router stands before this one
//	refused     the router does not want to open Port
//	conflict    Port already leads to another device
type PortStatus struct {
	State      string `json:"state"`
	ExternalIP string `json:"external_ip,omitempty"` // the router's, as it says; not public with cgnat and double_nat
	Method     string `json:"method,omitempty"`      // upnp|nat-pmp
	Port       int    `json:"port,omitempty"`
	Detail     string `json:"detail,omitempty"` // technical, English
}

// NodeNetwork is where a node stands.
type NodeNetwork struct {
	LocalIP string     `json:"local_ip"` // towards the internet
	Router  PortStatus `json:"router"`
	// Relay is how the link to Node.RelayAddress does, "" = it is not needed
	// now. See Invite.Problem without the "relay_".
	Relay string `json:"relay,omitempty"`
}

// Relay is the panel itself as a way in for nodes that cannot be reached: it
// listens on public ports and passes players on through a connection that the
// node opened. Off until an admin turns it on.
type Relay struct {
	Enabled   bool   `json:"enabled"`
	Host      string `json:"host"`       // where players connect: a name or address of this machine
	PortStart int    `json:"port_start"` // public ports to give out; the firewall has to let them through
	PortEnd   int    `json:"port_end"`
	Mbit      int    `json:"mbit"` // for each node, both directions together; 0 = no limit
}

// Invite answers what to send to friends who should play on a server, and how
// sure it is that they can connect.
type Invite struct {
	// Wait is why there is nothing to send yet; then the address is empty:
	//	world           the server is still getting its world
	//	world_lost      it is locked, because nobody knows whether its world arrived
	//	installing      it is being installed
	//	install_failed  that did not work
	//	suspended       an admin turned it off
	Wait    string `json:"wait,omitempty"`
	Address string `json:"address"` // host:port to send
	Game    string `json:"game"`
	Version string `json:"version"` // "" = not known
	// Way is how players get to the game:
	//	local   only within the network of the machine
	//	router  the home router passes the port on
	//	direct  to the public host of the node; how it leads here is not known
	//	relay   through a relay, which has the public address
	//	custom  to ServerDetail.PublicAddress; nobody here can see who comes that way
	Way string `json:"way"`
	// Reach is what is known about friends elsewhere:
	//	proven      somebody or something got through from the internet, see Proof
	//	unverified  nothing speaks against it, but nobody has tried
	//	unlikely    see Problem
	Reach string       `json:"reach"`
	Proof *InviteProof `json:"proof,omitempty"`
	// Problem is why friends probably cannot connect: lan|no_address|closed, or a
	// state of PortStatus: none|offline|cgnat|double_nat|refused|conflict. With a relay:
	//	relay_connecting  the link is being made
	//	relay_down        the relay does not answer
	//	relay_token       it does not know our token (any more)
	//	relay_key         something else answers in its place, or it was set up anew
	//	relay_disabled    it is turned off, or does not allow this port
	//	relay_full        it has no port left for us
	//	relay_missing     there is none to use
	//	relay_closed      the port did not answer from the internet; probably its firewall
	//	relay_lan         its address is not a public one
	//	relay_game        this game cannot be played through any relay
	// And for games that tell players themselves where to go (Minecraft: Bedrock
	// Edition), when the machine is behind a router:
	//	public_ip          the server was not told its public address, so friends
	//	                   reach it but do not get in
	//	public_ip_changed  it was told another one than the router has now
	//	public_ip_restart  it was told, but has not been restarted since
	// And with the way custom:
	//	custom_private  the address only works inside a private network, a VPN for example
	//	custom_game     such a game sends players on to addresses that a tunnel does not have
	Problem     string `json:"problem,omitempty"`
	ProblemPort int    `json:"problem_port,omitempty"`
	// Steps are what helps, the best first:
	//	open_ports  let the node open ports on the router (admin)
	//	forward     open Ports by hand on the router, towards LocalIP
	//	router      turn on UPnP or NAT-PMP in the router
	//	firewall    allow Ports in the firewall
	//	port        choose another port for the server
	//	host        enter the public address of the node (admin)
	//	friend      ask somebody to try
	//	provider    ask the provider for a public address
	//	online      the router has to get online first
	//	relay       turn on Relay for this server (admin); one is there
	//	relay_setup set up a relay (admin)
	//	relay_firewall allow the public port on the relay's machine
	//	relay_look  look at the relay (admin)
	//	relay_leave turn off Relay for this server (admin)
	//	public_ip   enter PublicIP in the variable PUBLIC_IP and restart the server
	//	restart     restart the server
	//	rented      run the server on a machine with a public address
	//	custom      enter PublicAddress, for a tunnel or a proxy
	//	custom_try  ask somebody to try and to tell
	//	custom_look see whether the tunnel runs and leads to the port of the server
	Steps   []string     `json:"steps"`
	Ports   []ServerPort `json:"ports"` // that players need
	LocalIP string       `json:"local_ip,omitempty"`
	// Home is the address for the network of the machine, with the way custom and
	// when it is known.
	Home string `json:"home,omitempty"`
	// AllowList is what a Minecraft server was last set to: "on" to let in only
	// players on its list, "off" everybody with the address, "" not known. It comes
	// from the game's own file, which may differ from the setting here. It is no
	// promise: Bedrock Edition can change it in the console without writing it down.
	AllowList string `json:"allow_list,omitempty"`
	// PublicIP goes with the step public_ip. "" = not known.
	PublicIP string `json:"public_ip,omitempty"`
	NodeID   string `json:"node_id"`
	NodeName string `json:"node_name"`
	// Relay: this server asks for a relay. RelayReady: there is one it could use.
	Relay      bool `json:"relay"`
	RelayReady bool `json:"relay_ready"`
	// BesideRelay is there with the way custom when Relay is on: friends are sent
	// the other address, but the relay goes on publishing the server.
	BesideRelay *InviteRelay `json:"beside_relay,omitempty"`
	// Up tells whether somebody could join now: the server runs or sleeps.
	Up bool `json:"up"`
	// Checkable means that the panel stands outside of the network of the node
	// and can try the address itself: POST …/invite/check.
	Checkable bool `json:"checkable"`
}

// InviteRelay is how a relay does that friends are not sent to.
type InviteRelay struct {
	Address string `json:"address,omitempty"` // that the relay gave out, "" = it never did
	Problem string `json:"problem,omitempty"` // relay_…, see Invite.Problem; "" = nothing is known to be wrong
}

type InviteProof struct {
	Kind string    `json:"kind"` // joined: somebody was connected from the internet; checked: the panel got through
	At   time.Time `json:"at"`
}
