package portmap

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	maxDescription = 256 << 10
	maxAnswer      = 32 << 10
	maxReplies     = 32 // datagrams looked at in one search
	maxServices    = 4  // WAN connections tried
	searchTime     = 3 * time.Second
	callTime       = 6 * time.Second
)

// Service types that can map ports, as their prefix before the version.
var wanServices = []string{"urn:schemas-upnp-org:service:WANIPConnection:", "urn:schemas-upnp-org:service:WANPPPConnection:"}

// igd is the WAN connection of a UPnP Internet Gateway Device.
type igd struct {
	http    *http.Client
	control string // URL on the gateway
	service string // its type
	local   netip.Addr
	label   string // description of our mappings
	forever bool   // it knows no leases
}

func (*igd) method() string { return "upnp" }

// findIGD searches for the gateway's description and takes the first WAN
// connection in it that has an address.
func findIGD(ctx context.Context, r Route, ssdp netip.AddrPort, ssdpPort uint16, label string) (*igd, netip.Addr, error) {
	client := onlyTo(r.Gateway)
	locations, err := search(ctx, r, ssdp, ssdpPort)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	var last error = errNoAnswer
	tried := 0
	for loc := range locations {
		if tried++; tried > maxServices {
			break
		}
		services, err := describe(ctx, client, loc, r.Gateway)
		if err != nil {
			last = err
			continue
		}
		for _, s := range services {
			g := &igd{http: client, control: s.control, service: s.kind, local: r.Local, label: label}
			ext, err := g.external(ctx)
			if err == nil {
				return g, ext, nil
			}
			last = err
		}
	}
	return nil, netip.Addr{}, last
}

// onlyTo is an HTTP client that can reach one address and follows nothing.
func onlyTo(gateway netip.Addr) *http.Client {
	d := &net.Dialer{Timeout: 3 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		if ap, err := netip.ParseAddrPort(address); err != nil || ap.Addr().Unmap() != gateway {
			return errors.New("not the gateway")
		}
		return nil
	}}
	return &http.Client{
		Timeout: callTime,
		Transport: &http.Transport{DialContext: d.DialContext, DisableKeepAlives: true, DisableCompression: true,
			ResponseHeaderTimeout: callTime, MaxResponseHeaderBytes: 16 << 10},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// onGateway accepts a URL only when it names the gateway by its address.
func onGateway(u *url.URL, gateway netip.Addr) bool {
	a, err := netip.ParseAddr(u.Hostname())
	return err == nil && a.Unmap() == gateway && u.Scheme == "http" && u.User == nil
}

// search returns the addresses of descriptions as they come in. The gateway is
// asked directly too: many firewalls drop answers to a multicast question.
func search(ctx context.Context, r Route, ssdp netip.AddrPort, port uint16) (<-chan string, error) {
	c, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(r.Local, 0)))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, searchTime)
	ask := func() {
		for _, st := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:1", "urn:schemas-upnp-org:device:InternetGatewayDevice:2"} {
			msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: " + st + "\r\n\r\n"
			for _, to := range []netip.AddrPort{netip.AddrPortFrom(r.Gateway, port), ssdp} {
				c.WriteToUDPAddrPort([]byte(msg), to) //nolint:errcheck // the other way may work
			}
		}
	}
	out := make(chan string, maxReplies)
	go func() {
		defer close(out)
		defer cancel()
		defer c.Close()
		defer context.AfterFunc(ctx, func() { c.Close() })()
		again := time.AfterFunc(time.Second, ask)
		defer again.Stop()
		buf := make([]byte, 2048)
		seen := map[string]bool{}
		for range maxReplies {
			n, from, err := c.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			if from.Addr().Unmap() != r.Gateway {
				continue // a TV, or somebody who wants to be the router
			}
			loc := location(buf[:n])
			u, err := url.Parse(loc)
			if err != nil || !onGateway(u, r.Gateway) || seen[loc] {
				continue
			}
			seen[loc] = true
			out <- loc
		}
	}()
	ask()
	return out, nil
}

func location(datagram []byte) string {
	res, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(datagram)), nil)
	if err != nil || res.StatusCode != http.StatusOK {
		return ""
	}
	return res.Header.Get("Location")
}

type service struct{ kind, control string }

type device struct {
	Services []struct {
		Type    string `xml:"serviceType"`
		Control string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []device `xml:"deviceList>device"`
}

func describe(ctx context.Context, client *http.Client, location string, gateway netip.Addr) ([]service, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errNoAnswer
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("its description answers with status %d", res.StatusCode)
	}
	body, err := readLimited(res.Body, maxDescription)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Base   string `xml:"URLBase"`
		Device device `xml:"device"`
	}
	if err := xmlDecoder(body).Decode(&doc); err != nil {
		return nil, errors.New("its description is not valid")
	}
	base, _ := url.Parse(location)
	if b, err := url.Parse(strings.TrimSpace(doc.Base)); err == nil && b.Host != "" && onGateway(b, gateway) {
		base = b
	}
	var out []service
	var walk func(d device, depth int)
	walk = func(d device, depth int) {
		for _, s := range d.Services {
			kind := strings.TrimSpace(s.Type)
			for _, prefix := range wanServices {
				version, ok := strings.CutPrefix(kind, prefix)
				if !ok || (version != "1" && version != "2") || len(out) >= maxServices {
					continue
				}
				if ref, err := base.Parse(strings.TrimSpace(s.Control)); err == nil && onGateway(ref, gateway) {
					out = append(out, service{kind, ref.String()})
				}
			}
		}
		if depth < 4 {
			for _, sub := range d.Devices {
				walk(sub, depth+1)
			}
		}
	}
	walk(doc.Device, 0)
	if len(out) == 0 {
		return nil, errors.New("it is no internet gateway")
	}
	return out, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, errNoAnswer
	}
	if int64(len(b)) > limit {
		return nil, errors.New("its answer is too long")
	}
	return b, nil
}

// xmlDecoder is as strict as Go's parser: no external entities, no DTDs worth
// the name. Routers with an odd charset only use ASCII anyway.
func xmlDecoder(b []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	return d
}

// soapError is a refusal with its number. The text of the router is left out.
type soapError int

func (e soapError) Error() string {
	switch e {
	case 401, 501, 602, 606:
		return fmt.Sprintf("it does not allow this (code %d)", int(e))
	case 728:
		return "its table is full (code 728)"
	}
	return fmt.Sprintf("it refused with code %d", int(e))
}

const (
	noSuchEntry   = soapError(714)
	noSuchIndex   = soapError(713)
	taken         = soapError(718)
	takenByRouter = soapError(729)
	noLeases      = soapError(725)
)

type arg struct{ name, value string }

// call runs one action and returns the leaves of the answer by name.
func (g *igd) call(ctx context.Context, action string, args ...arg) (map[string]string, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` +
		action + ` xmlns:u="` + g.service + `">`)
	for _, a := range args {
		b.WriteString("<" + a.name + ">")
		xml.EscapeText(&b, []byte(a.value)) //nolint:errcheck // a strings.Builder never fails
		b.WriteString("</" + a.name + ">")
	}
	b.WriteString("</u:" + action + "></s:Body></s:Envelope>")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.control, strings.NewReader(b.String()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header["SOAPAction"] = []string{`"` + g.service + "#" + action + `"`} // some compare the case
	res, err := g.http.Do(req)
	if err != nil {
		return nil, errNoAnswer
	}
	defer res.Body.Close()
	body, err := readLimited(res.Body, maxAnswer)
	if err != nil {
		return nil, err
	}
	out := leaves(body)
	if code, err := strconv.Atoi(out["errorCode"]); err == nil && code > 0 && code < 1000 {
		return nil, soapError(code)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("it answered with status %d", res.StatusCode)
	}
	return out, nil
}

// leaves collects the text of all elements by their local name.
func leaves(body []byte) map[string]string {
	d := xmlDecoder(body)
	out := map[string]string{}
	name, text := "", ""
	for len(out) < 64 {
		t, err := d.Token()
		if err != nil {
			break
		}
		switch t := t.(type) {
		case xml.StartElement:
			name, text = t.Name.Local, ""
		case xml.CharData:
			if len(text)+len(t) < 1024 {
				text += string(t)
			}
		case xml.EndElement:
			if t.Name.Local == name {
				out[name] = strings.TrimSpace(text)
			}
			name = ""
		}
	}
	return out
}

func (g *igd) external(ctx context.Context) (netip.Addr, error) {
	out, err := g.call(ctx, "GetExternalIPAddress")
	if err != nil {
		return netip.Addr{}, err
	}
	a, err := netip.ParseAddr(out["NewExternalIPAddress"])
	if err != nil || !a.Is4() || a.IsUnspecified() {
		return netip.Addr{}, errOffline
	}
	return a, nil
}

func key(p Port) []arg {
	return []arg{{"NewRemoteHost", ""}, {"NewExternalPort", strconv.Itoa(p.Port)}, {"NewProtocol", strings.ToUpper(p.Protocol)}}
}

type holder int

const (
	nobody holder = iota
	us
	usByHand // to this machine, but somebody else made it
	somebody
)

// holds looks who has a port now. Routers differ in what they do with a second
// mapping of the same port, some replace it silently, so it is asked first.
func (g *igd) holds(ctx context.Context, p Port) (holder, error) {
	out, err := g.call(ctx, "GetSpecificPortMappingEntry", key(p)...)
	switch {
	case errors.Is(err, noSuchEntry) || errors.Is(err, noSuchIndex):
		return nobody, nil
	case err != nil:
		return nobody, err
	case out["NewPortMappingDescription"] == g.label:
		return us, nil // also when it leads to the address this machine had yesterday
	case out["NewInternalClient"] == g.local.String() && out["NewInternalPort"] == strconv.Itoa(p.Port):
		return usByHand, nil
	}
	return somebody, nil
}

func (g *igd) open(ctx context.Context, p Port, lease time.Duration) (bool, error) {
	switch h, err := g.holds(ctx, p); {
	case errors.Is(err, errNoAnswer):
		return false, err
	case err != nil: // some routers cannot tell; then AddPortMapping has to
	case h == usByHand:
		return false, nil
	case h == somebody:
		return false, errConflict
	}
	add := func(seconds int) error {
		_, err := g.call(ctx, "AddPortMapping", append(key(p), arg{"NewInternalPort", strconv.Itoa(p.Port)}, arg{"NewInternalClient", g.local.String()},
			arg{"NewEnabled", "1"}, arg{"NewPortMappingDescription", g.label}, arg{"NewLeaseDuration", strconv.Itoa(seconds)})...)
		return err
	}
	seconds := int(lease.Seconds())
	if g.forever {
		seconds = 0
	}
	err := add(seconds)
	if errors.Is(err, noLeases) {
		g.forever = true // what we made is in the file, so that it is closed later
		err = add(0)
	}
	if errors.Is(err, taken) || errors.Is(err, takenByRouter) {
		return false, errConflict
	}
	return err == nil, err
}

func (g *igd) close(ctx context.Context, p Port) error {
	h, err := g.holds(ctx, p)
	if err != nil {
		return err
	}
	if h != us {
		return nil // it ended, or belongs to somebody else by now
	}
	_, err = g.call(ctx, "DeletePortMapping", key(p)...)
	if errors.Is(err, noSuchEntry) {
		return nil
	}
	return err
}
