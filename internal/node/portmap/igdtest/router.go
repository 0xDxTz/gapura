// Package igdtest is a home router for tests: it answers SSDP, UPnP IGD and
// NAT-PMP on loopback and really passes connections on. What it calls the
// internet is another loopback address.
package igdtest

import (
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Entry is one line of the router's table.
type Entry struct {
	Client      string
	Port        int
	Description string
	Lease       int // seconds, 0 = for ever
	stop        func()
}

type Router struct {
	LAN netip.Addr // of the router in the local network, where it is asked

	SSDP    netip.AddrPort
	PMPPort uint16

	mu       sync.Mutex
	table    map[string]Entry // "tcp 25565"
	calls    []string         // actions that were asked for
	External string           // what it says its address is; default: a public one
	UPnP     bool
	PMP      bool
	Forever  bool   // knows only permanent mappings
	Refuse   int    // UPnP error for AddPortMapping, 0 = none
	Location string // instead of the real address of its description
	Hostile  http.HandlerFunc

	web *httptest.Server
	udp net.PacketConn
	pmp net.PacketConn
}

// New starts a router on 127.0.0.1.
func New() (*Router, error) {
	r := &Router{LAN: netip.MustParseAddr("127.0.0.1"), External: "8.8.4.4", UPnP: true, PMP: true, table: map[string]Entry{}}
	var err error
	if r.udp, err = net.ListenPacket("udp4", "127.0.0.1:0"); err != nil {
		return nil, err
	}
	if r.pmp, err = net.ListenPacket("udp4", "127.0.0.1:0"); err != nil {
		return nil, err
	}
	r.SSDP = r.udp.LocalAddr().(*net.UDPAddr).AddrPort()
	r.PMPPort = r.pmp.LocalAddr().(*net.UDPAddr).AddrPort().Port()
	r.web = httptest.NewServer(http.HandlerFunc(r.serve))
	go r.answerSearches()
	go r.answerPMP()
	return r, nil
}

func (r *Router) Close() {
	r.web.Close()
	r.udp.Close()
	r.pmp.Close()
	r.Reboot()
}

// Reboot forgets every mapping, as routers do.
func (r *Router) Reboot() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, e := range r.table {
		if e.stop != nil {
			e.stop()
		}
		delete(r.table, k)
	}
}

// Do changes settings while nobody looks.
func (r *Router) Do(fn func(*Router)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(r)
}

// Put adds a mapping of somebody else.
func (r *Router) Put(protocol string, port int, e Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.table[key(protocol, port)] = e
}

func (r *Router) Table() map[string]Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]Entry{}
	for k, e := range r.table {
		e.stop = nil
		out[k] = e
	}
	return out
}

func (r *Router) Calls() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.calls...)
}

// Outside is where players find an external port. Games listen on every address
// of this machine, so the number is another one: only the router leads there.
func Outside(port int) string {
	if port += 20000; port > 65535 {
		port -= 40000
	}
	return net.JoinHostPort("127.0.0.2", strconv.Itoa(port))
}

func key(protocol string, port int) string {
	return strings.ToLower(protocol) + " " + strconv.Itoa(port)
}

// add is called with the lock held.
func (r *Router) add(protocol string, port int, e Entry) {
	k := key(protocol, port)
	if old, ok := r.table[k]; ok && old.stop != nil {
		old.stop()
	}
	target := net.JoinHostPort(e.Client, strconv.Itoa(e.Port))
	outside := Outside(port)
	if strings.EqualFold(protocol, "tcp") {
		e.stop = forwardTCP(outside, target)
	} else {
		e.stop = forwardUDP(outside, target)
	}
	r.table[k] = e
}

func (r *Router) drop(protocol string, port int) bool {
	k := key(protocol, port)
	e, ok := r.table[k]
	if ok && e.stop != nil {
		e.stop()
	}
	delete(r.table, k)
	return ok
}

func forwardTCP(outside, target string) func() {
	l, err := net.Listen("tcp", outside)
	if err != nil {
		return func() {}
	}
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer in.Close()
				out, err := net.Dial("tcp", target)
				if err != nil {
					return
				}
				defer out.Close()
				go func() { io.Copy(out, in); out.(*net.TCPConn).CloseWrite() }()
				io.Copy(in, out)
			}()
		}
	}()
	return func() { l.Close() }
}

func forwardUDP(outside, target string) func() {
	l, err := net.ListenPacket("udp", outside)
	if err != nil {
		return func() {}
	}
	go func() {
		flows := map[string]net.Conn{}
		buf := make([]byte, 65536)
		for {
			n, from, err := l.ReadFrom(buf)
			if err != nil {
				for _, c := range flows {
					c.Close()
				}
				return
			}
			c := flows[from.String()]
			if c == nil {
				if c, err = net.Dial("udp", target); err != nil {
					continue
				}
				flows[from.String()] = c
				go func() {
					b := make([]byte, 65536)
					for {
						n, err := c.Read(b)
						if err != nil {
							return
						}
						l.WriteTo(b[:n], from)
					}
				}()
			}
			c.Write(buf[:n])
		}
	}()
	return func() { l.Close() }
}

func (r *Router) answerSearches() {
	buf := make([]byte, 2048)
	for {
		n, from, err := r.udp.ReadFrom(buf)
		if err != nil {
			return
		}
		r.mu.Lock()
		on, loc := r.UPnP, r.Location
		r.mu.Unlock()
		if !on || !strings.Contains(string(buf[:n]), "InternetGatewayDevice:1") {
			continue
		}
		if loc == "" {
			loc = r.web.URL + "/desc.xml"
		}
		fmt.Fprintf(answer{r.udp, from}, "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=120\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\nEXT:\r\nLOCATION: %s\r\n\r\n", loc)
	}
}

type answer struct {
	c  net.PacketConn
	to net.Addr
}

func (a answer) Write(b []byte) (int, error) { return a.c.WriteTo(b, a.to) }

const description = `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion>
<device><deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType><friendlyName>Test router</friendlyName>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:Layer3Forwarding:1</serviceType><controlURL>/l3f</controlURL></service></serviceList>
<deviceList><device><deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType>
<deviceList><device><deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:1</deviceType><serviceList>
<service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl/wan</controlURL></service>
</serviceList></device></deviceList></device></deviceList></device></root>`

func (r *Router) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	hostile := r.Hostile
	r.mu.Unlock()
	if hostile != nil {
		hostile(w, req)
		return
	}
	switch req.URL.Path {
	case "/desc.xml":
		io.WriteString(w, description)
	case "/ctl/wan":
		_, action, _ := strings.Cut(strings.Trim(req.Header.Get("SOAPAction"), `"`), "#")
		in := map[string]string{}
		d := xml.NewDecoder(req.Body)
		name := ""
		for {
			t, err := d.Token()
			if err != nil {
				break
			}
			switch t := t.(type) {
			case xml.StartElement:
				name = t.Name.Local
			case xml.CharData:
				in[name] += string(t)
			case xml.EndElement:
				name = ""
			}
		}
		r.action(w, action, in)
	default:
		http.NotFound(w, req)
	}
}

func (r *Router) action(w http.ResponseWriter, action string, in map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, action)
	fail := func(code int) {
		w.WriteHeader(500)
		fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>%d</errorCode><errorDescription>something the router says</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, code)
	}
	reply := func(kv ...string) {
		fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:%sResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1">`, action)
		for i := 0; i < len(kv); i += 2 {
			fmt.Fprintf(w, "<%s>", kv[i])
			xml.EscapeText(w, []byte(kv[i+1]))
			fmt.Fprintf(w, "</%s>", kv[i])
		}
		fmt.Fprintf(w, "</u:%sResponse></s:Body></s:Envelope>", action)
	}
	port, _ := strconv.Atoi(in["NewExternalPort"])
	switch action {
	case "GetExternalIPAddress":
		reply("NewExternalIPAddress", r.External)
	case "GetSpecificPortMappingEntry":
		e, ok := r.table[key(in["NewProtocol"], port)]
		if !ok {
			fail(714)
			return
		}
		reply("NewInternalPort", strconv.Itoa(e.Port), "NewInternalClient", e.Client, "NewEnabled", "1",
			"NewPortMappingDescription", e.Description, "NewLeaseDuration", strconv.Itoa(e.Lease))
	case "AddPortMapping":
		lease, _ := strconv.Atoi(in["NewLeaseDuration"])
		inner, _ := strconv.Atoi(in["NewInternalPort"])
		if r.Refuse != 0 {
			fail(r.Refuse)
			return
		}
		if r.Forever && lease != 0 {
			fail(725)
			return
		}
		r.add(in["NewProtocol"], port, Entry{Client: in["NewInternalClient"], Port: inner, Description: in["NewPortMappingDescription"], Lease: lease})
		reply()
	case "DeletePortMapping":
		if !r.drop(in["NewProtocol"], port) {
			fail(714)
			return
		}
		reply()
	default:
		fail(401)
	}
}

func (r *Router) answerPMP() {
	buf := make([]byte, 64)
	start := time.Now()
	for {
		n, from, err := r.pmp.ReadFrom(buf)
		if err != nil {
			return
		}
		r.mu.Lock()
		if !r.PMP || n < 2 || buf[0] != 0 {
			r.mu.Unlock()
			continue
		}
		res := []byte{0, buf[1] + 128, 0, 0}
		res = binary.BigEndian.AppendUint32(res, uint32(time.Since(start).Seconds()))
		switch {
		case buf[1] == 0:
			r.calls = append(r.calls, "pmp external")
			ext := netip.MustParseAddr(r.External).As4()
			res = append(res, ext[:]...)
		case (buf[1] == 1 || buf[1] == 2) && n >= 12:
			protocol := map[byte]string{1: "udp", 2: "tcp"}[buf[1]]
			inner, outer := int(binary.BigEndian.Uint16(buf[4:])), int(binary.BigEndian.Uint16(buf[6:]))
			lease := int(binary.BigEndian.Uint32(buf[8:]))
			client := from.(*net.UDPAddr).IP.String()
			r.calls = append(r.calls, "pmp map")
			if lease == 0 {
				if e, ok := r.table[key(protocol, inner)]; ok && e.Client == client {
					r.drop(protocol, inner)
				}
			} else {
				if e, ok := r.table[key(protocol, outer)]; ok && e.Client != client {
					outer += 1000 // taken; it offers another one
				}
				r.add(protocol, outer, Entry{Client: client, Port: inner, Lease: lease})
			}
			res = binary.BigEndian.AppendUint16(res, uint16(inner))
			res = binary.BigEndian.AppendUint16(res, uint16(outer))
			res = binary.BigEndian.AppendUint32(res, uint32(lease))
		}
		r.mu.Unlock()
		r.pmp.WriteTo(res, from)
	}
}
