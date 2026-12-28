package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/netguard"
	"github.com/0xDxTz/game-panel/internal/nodeapi"
)

// Config describes a bucket on AWS S3 or anything that speaks its protocol.
type Config struct {
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	PathStyle bool   `json:"path_style"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"` // sealed in the database, plain in a Client
	Default   bool   `json:"default"`
}

// Client signs requests with AWS Signature Version 4. It knows the few calls
// that backups need, which is a small part of any S3 library.
type Client struct {
	Config
	base *url.URL
	http *http.Client
	now  func() time.Time
}

// maxPresign is the longest validity the protocol allows.
const maxPresign = 7 * 24 * time.Hour

func newClient(c Config) (*Client, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, err
	}
	if !c.PathStyle {
		u.Host = c.Bucket + "." + u.Host
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 5 * time.Minute // joining many parts takes a while
	return &Client{Config: c, base: u, now: time.Now, http: &http.Client{
		Transport: t,
		// A redirect means a wrong region or address, and the signature would not fit it.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Private tells whether the storage is on a private network, which an admin may
// choose. Nodes only connect to one when they are told so.
func (c *Client) Private(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	list, err := net.DefaultResolver.LookupNetIP(ctx, "ip", c.base.Hostname())
	return err == nil && slices.ContainsFunc(list, netguard.IsPrivate)
}

// Error is what the storage answered.
type Error struct {
	Status  int
	Code    string `xml:"Code"`
	Message string `xml:"Message"`
	Region  string `xml:"Region"`
}

func (e *Error) Error() string {
	return strings.TrimSpace(fmt.Sprintf("%d %s %s", e.Status, e.Code, e.Message))
}

func notFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound && e.Code != "NoSuchBucket"
}

// ---------- signing ----------

const unsigned = "UNSIGNED-PAYLOAD"

// encode escapes everything but unreserved characters, as the signature wants
// it; net/url leaves some others alone.
func encode(s string, slash bool) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0 || c == '/' && !slash {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func encodeQuery(q url.Values) string {
	var parts []string
	for k, values := range q {
		for _, v := range values {
			parts = append(parts, encode(k, true)+"="+encode(v, true))
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, "&")
}

func (c *Client) url(key string, q url.Values) *url.URL {
	u := *c.base
	p := strings.TrimRight(u.Path, "/") + "/"
	if c.PathStyle {
		p += c.Bucket
		if key != "" {
			p += "/"
		}
	}
	u.Path = p + key
	u.RawPath = encode(u.Path, false)
	u.RawQuery = encodeQuery(q)
	return &u
}

func mac(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// signature covers method, address, headers (sorted "name:value\n" lines) and
// the hash of the body.
func (c *Client) signature(method string, u *url.URL, headers, names, payload string, at time.Time) string {
	request := strings.Join([]string{method, u.EscapedPath(), u.RawQuery, headers, names, payload}, "\n")
	date := at.Format("20060102")
	toSign := "AWS4-HMAC-SHA256\n" + at.Format("20060102T150405Z") + "\n" + c.scope(at) + "\n" + sum([]byte(request))
	key := mac(mac(mac(mac([]byte("AWS4"+c.SecretKey), date), c.Region), "s3"), "aws4_request")
	return hex.EncodeToString(mac(key, toSign))
}

func (c *Client) scope(at time.Time) string {
	return at.Format("20060102") + "/" + c.Region + "/s3/aws4_request"
}

// presign returns an address that allows one kind of request without a key.
func (c *Client) presign(method, key string, q url.Values, valid time.Duration) string {
	at := c.now().UTC()
	all := url.Values{
		"X-Amz-Algorithm":     {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":    {c.AccessKey + "/" + c.scope(at)},
		"X-Amz-Date":          {at.Format("20060102T150405Z")},
		"X-Amz-Expires":       {strconv.Itoa(int(min(valid, maxPresign) / time.Second))},
		"X-Amz-SignedHeaders": {"host"},
	}
	for k, v := range q {
		all[k] = v
	}
	u := c.url(key, all)
	s := c.signature(method, u, "host:"+u.Host+"\n", "host", unsigned, at)
	return u.String() + "&X-Amz-Signature=" + s
}

// do sends a request with a small body; the caller closes the answer.
func (c *Client) do(ctx context.Context, method, key string, q url.Values, body []byte) (*http.Response, error) {
	u := c.url(key, q)
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.URL = u // parsing may have undone the escaping that is signed
	at, payload := c.now().UTC(), sum(body)
	date := at.Format("20060102T150405Z")
	req.Header.Set("X-Amz-Date", date)
	req.Header.Set("X-Amz-Content-Sha256", payload)
	names := "host;x-amz-content-sha256;x-amz-date"
	headers := "host:" + u.Host + "\nx-amz-content-sha256:" + payload + "\nx-amz-date:" + date + "\n"
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.AccessKey, c.scope(at), names, c.signature(method, u, headers, names, payload, at)))
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		return nil, readError(res)
	}
	return res, nil
}

const maxAnswer = 4 << 20

func readError(res *http.Response) error {
	e := &Error{Status: res.StatusCode}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if xml.Unmarshal(b, e) != nil || e.Code == "" {
		e.Code = http.StatusText(res.StatusCode)
	}
	if e.Region == "" {
		e.Region = res.Header.Get("X-Amz-Bucket-Region")
	}
	return e
}

// call decodes the XML answer into out, which may be nil.
func (c *Client) call(ctx context.Context, method, key string, q url.Values, body []byte, out any) error {
	res, err := c.do(ctx, method, key, q, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return err
	}
	// Completing an upload can fail after the status 200 was sent.
	if bytes.Contains(b, []byte("<Error>")) {
		e := &Error{Status: http.StatusBadRequest}
		if xml.Unmarshal(b, e) == nil && e.Code != "" {
			if slices.Contains([]string{"InternalError", "ServiceUnavailable", "SlowDown"}, e.Code) {
				e.Status = http.StatusServiceUnavailable
			}
			return e
		}
	}
	if out == nil {
		return nil
	}
	return xml.Unmarshal(b, out)
}

// ---------- objects ----------

// Put stores a small object.
func (c *Client) Put(ctx context.Context, key string, body []byte) error {
	return c.call(ctx, "PUT", key, nil, body, nil)
}

// Get reads a small object.
func (c *Client) Get(ctx context.Context, key string) ([]byte, error) {
	res, err := c.do(ctx, "GET", key, nil, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, maxAnswer))
}

// Size returns the size of an object.
func (c *Client) Size(ctx context.Context, key string) (int64, error) {
	res, err := c.do(ctx, "HEAD", key, nil, nil)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.ContentLength, nil
}

// Delete removes an object; one that does not exist is fine.
func (c *Client) Delete(ctx context.Context, key string) error {
	if err := c.call(ctx, "DELETE", key, nil, nil, nil); err != nil && !notFound(err) {
		return err
	}
	return nil
}

// GetURL allows anyone who has it to download an object. A name makes
// browsers save it under that name.
func (c *Client) GetURL(key string, valid time.Duration, disposition string) string {
	q := url.Values{}
	if disposition != "" {
		q.Set("response-content-disposition", disposition)
		q.Set("response-content-type", "application/zstd")
	}
	return c.presign("GET", key, q, valid)
}

// ---------- multipart uploads ----------

// StartUpload begins an upload whose parts may arrive for as long as their
// addresses are valid.
func (c *Client) StartUpload(ctx context.Context, key string) (uploadID string, err error) {
	var out struct{ UploadId string } //nolint:revive // the name in the protocol
	if err := c.call(ctx, "POST", key, url.Values{"uploads": {""}}, nil, &out); err != nil {
		return "", err
	}
	if out.UploadId == "" {
		return "", errors.New("the storage did not name the upload")
	}
	return out.UploadId, nil
}

const (
	mib      = 1 << 20
	maxParts = 10_000 // of one upload, set by S3
	minParts = 128
)

// Target addresses enough parts for an archive that is expected to have about
// size bytes. An upload may use fewer; unused addresses simply expire. The node
// holds a part in memory, so parts only grow when there would be too many.
func (c *Client) Target(key, uploadID string, size int64) *nodeapi.UploadTarget {
	room := 2*max(size, 0) + minParts*16*mib // the server may grow, and files that do not compress take a bit more
	part := int64(16 * mib)
	for room/part >= maxParts {
		part *= 2
	}
	urls := make([]string, min(room/part+1, maxParts))
	for i := range urls {
		urls[i] = c.presign("PUT", key, url.Values{"partNumber": {strconv.Itoa(i + 1)}, "uploadId": {uploadID}}, maxPresign)
	}
	return &nodeapi.UploadTarget{PartSize: part, URLs: urls}
}

// FinishUpload joins the parts. It may be repeated: when an earlier answer got
// lost, the object is already there.
func (c *Client) FinishUpload(ctx context.Context, key, uploadID string, parts []nodeapi.UploadedPart, size int64) error {
	type part struct {
		PartNumber int
		ETag       string
	}
	body := struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Part    []part
	}{}
	for _, p := range parts {
		body.Part = append(body.Part, part{p.Number, p.ETag})
	}
	b, err := xml.Marshal(body)
	if err != nil {
		return err
	}
	err = c.call(ctx, "POST", key, url.Values{"uploadId": {uploadID}}, b, nil)
	if err != nil && !notFound(err) {
		return err
	}
	have, serr := c.Size(ctx, key)
	if serr != nil {
		return errors.Join(err, serr)
	}
	if have != size {
		return fmt.Errorf("the stored object has %d bytes instead of %d", have, size)
	}
	return nil
}

// Discard removes whatever exists under key: unfinished uploads and the object.
func (c *Client) Discard(ctx context.Context, key, uploadID string) error {
	ids := []string{}
	if uploadID != "" {
		ids = append(ids, uploadID)
	} else {
		// The panel may have stopped before it could note the id.
		var out struct {
			Upload []struct{ Key, UploadId string } //nolint:revive
		}
		err := c.call(ctx, "GET", "", url.Values{"uploads": {""}, "prefix": {key}}, nil, &out)
		var e *Error
		if err != nil && !errors.As(err, &e) { // not every storage can list them
			return err
		}
		for _, u := range out.Upload {
			if u.Key == key {
				ids = append(ids, u.UploadId)
			}
		}
	}
	for _, id := range ids {
		if err := c.call(ctx, "DELETE", key, url.Values{"uploadId": {id}}, nil, nil); err != nil && !notFound(err) {
			return err
		}
	}
	return c.Delete(ctx, key)
}
