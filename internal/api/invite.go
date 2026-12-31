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
}

// Invite answers what to send to friends who should play on a server, and how
// sure it is that they can connect.
type Invite struct {
	Address string `json:"address"` // host:port to send
	Game    string `json:"game"`
	Version string `json:"version"` // "" = not known
	// Way is how players get to the game:
	//	local   only within the network of the machine
	//	router  the home router passes the port on
	//	direct  to the public host of the node; how it leads here is not known
	Way string `json:"way"`
	// Reach is what is known about friends elsewhere:
	//	proven      somebody or something got through from the internet, see Proof
	//	unverified  nothing speaks against it, but nobody has tried
	//	unlikely    see Problem
	Reach string       `json:"reach"`
	Proof *InviteProof `json:"proof,omitempty"`
	// Problem is why friends probably cannot connect: lan|no_address|closed, or a
	// state of PortStatus: none|offline|cgnat|double_nat|refused|conflict.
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
	Steps    []string     `json:"steps"`
	Ports    []ServerPort `json:"ports"` // that players need
	LocalIP  string       `json:"local_ip,omitempty"`
	NodeID   string       `json:"node_id"`
	NodeName string       `json:"node_name"`
	// Up tells whether somebody could join now: the server runs or sleeps.
	Up bool `json:"up"`
	// Checkable means that the panel stands outside of the network of the node
	// and can try the address itself: POST …/invite/check.
	Checkable bool `json:"checkable"`
}

type InviteProof struct {
	Kind string    `json:"kind"` // joined: somebody was connected from the internet; checked: the panel got through
	At   time.Time `json:"at"`
}
