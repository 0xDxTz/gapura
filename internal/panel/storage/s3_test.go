package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/nodeapi"
	"github.com/0xDxTz/game-panel/internal/panel/storage/s3test"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The two examples in Amazon's description of Signature Version 4.
func TestPublishedSignatures(t *testing.T) {
	c, err := newClient(Config{Endpoint: "https://s3.amazonaws.com", Region: "us-east-1", Bucket: "examplebucket",
		AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"})
	must(t, err)
	at := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return at }
	want := "https://examplebucket.s3.amazonaws.com/test.txt?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Credential=AKIAIOSFODNN7EXAMPLE%2F20130524%2Fus-east-1%2Fs3%2Faws4_request&X-Amz-Date=20130524T000000Z&X-Amz-Expires=86400&X-Amz-SignedHeaders=host&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if got := c.presign("GET", "test.txt", nil, 24*time.Hour); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	u, empty := c.url("", url.Values{"lifecycle": {""}}), sum(nil)
	got := c.signature("GET", u, "host:"+u.Host+"\nx-amz-content-sha256:"+empty+"\nx-amz-date:20130524T000000Z\n",
		"host;x-amz-content-sha256;x-amz-date", empty, at)
	if got != "fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543" {
		t.Error(got)
	}
}

func fetch(t *testing.T, method, address string, body []byte) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, address, bytes.NewReader(body))
	must(t, err)
	res, err := http.DefaultClient.Do(req)
	must(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	must(t, err)
	return res, b
}

// exercise does with a storage all that backups need.
func exercise(t *testing.T, c *Client) {
	t.Helper()
	ctx := context.Background()
	key := c.Key("server", "odd name+(1) ü")
	must(t, c.Put(ctx, key, []byte("small")))
	got, err := c.Get(ctx, key)
	if err != nil || string(got) != "small" {
		t.Fatalf("%q %v", got, err)
	}
	res, body := fetch(t, "GET", c.GetURL(key, time.Minute, `attachment; filename="My World.tar.zst"`), nil)
	if res.StatusCode != 200 || string(body) != "small" || res.Header.Get("Content-Disposition") != `attachment; filename="My World.tar.zst"` {
		t.Errorf("presigned GET: %s %q %v", res.Status, body, res.Header)
	}
	if res, _ := fetch(t, "PUT", c.GetURL(key, time.Minute, ""), []byte("evil")); res.StatusCode != http.StatusForbidden {
		t.Errorf("an address to read can write: %s", res.Status)
	}
	must(t, c.Delete(ctx, key))
	must(t, c.Delete(ctx, key))
	if _, err := c.Size(ctx, key); !notFound(err) {
		t.Errorf("Size of a deleted object: %v", err)
	}

	id, err := c.StartUpload(ctx, key)
	must(t, err)
	target := c.Target(key, id, 1<<20)
	data := make([]byte, 16<<20+123)
	rand.Read(data)
	var parts []nodeapi.UploadedPart
	for i, b := range [][]byte{data[:target.PartSize], data[target.PartSize:]} {
		res, body := fetch(t, "PUT", target.URLs[i], b)
		if res.StatusCode != 200 {
			t.Fatalf("part %d: %s %s", i, res.Status, body)
		}
		parts = append(parts, nodeapi.UploadedPart{Number: i + 1, ETag: res.Header.Get("ETag")})
	}
	if err := c.FinishUpload(ctx, key, id, []nodeapi.UploadedPart{{Number: 1, ETag: `"0123456789abcdef0123456789abcdef"`}}, 1); err == nil || Temporary(err) {
		t.Errorf("wrong parts: %v", err)
	}
	must(t, c.FinishUpload(ctx, key, id, parts, int64(len(data))))
	must(t, c.FinishUpload(ctx, key, id, parts, int64(len(data)))) // the first answer may have got lost
	if _, body := fetch(t, "GET", c.GetURL(key, time.Minute, ""), nil); !bytes.Equal(body, data) {
		t.Error("the object differs")
	}
	must(t, c.Discard(ctx, key, id))
	if _, err := c.Size(ctx, key); !notFound(err) {
		t.Errorf("Size of a discarded object: %v", err)
	}

	// An upload whose id got lost is found by its key.
	id, err = c.StartUpload(ctx, key)
	must(t, err)
	fetch(t, "PUT", c.Target(key, id, 0).URLs[0], []byte("part"))
	must(t, c.Discard(ctx, key, ""))
	if err := c.FinishUpload(ctx, key, id, parts, 4); err == nil {
		t.Error("the abandoned upload is still there")
	}
	must(t, tryObject(ctx, c))

	bad := c.Config
	bad.SecretKey += "x"
	wrong, err := newClient(bad)
	must(t, err)
	if err := tryObject(ctx, wrong); err == nil || !strings.Contains(err.Error(), "secret key") {
		t.Errorf("wrong secret: %v", err)
	}
	bad = c.Config
	bad.Bucket = "no-such-bucket"
	wrong, err = newClient(bad)
	must(t, err)
	if err := tryObject(ctx, wrong); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("wrong bucket: %v", err)
	}
}

func TestClient(t *testing.T) {
	s := s3test.New()
	defer s.Close()
	c, err := newClient(Config{Endpoint: s.URL, Region: s3test.Region, Bucket: s3test.Bucket, Prefix: "my backups/a", PathStyle: true, AccessKey: s3test.Access, SecretKey: s3test.Secret})
	must(t, err)
	exercise(t, c)
	if len(s.Keys()) != 0 || s.Uploads() != 0 {
		t.Error("left behind:", s.Keys(), s.Uploads())
	}
}

func TestMinIO(t *testing.T) {
	bin, err := exec.LookPath("minio")
	if err != nil {
		t.Skip("minio is not installed")
	}
	const addr = "127.0.0.1:22090"
	if l, err := net.Listen("tcp", addr); err != nil {
		t.Skip("port in use")
	} else {
		l.Close()
	}
	dir := t.TempDir()
	must(t, os.Mkdir(dir+"/bucket", 0o755))
	cmd := exec.Command(bin, "server", "--quiet", "--address", addr, "--console-address", "127.0.0.1:22091", dir)
	cmd.Env = append(os.Environ(), "HOME="+dir, "MINIO_ROOT_USER=gapura", "MINIO_ROOT_PASSWORD=only-for-this-test", "MINIO_CI_CD=1", "MINIO_BROWSER=off")
	must(t, cmd.Start())
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	for range 100 {
		if res, err := http.Get("http://" + addr + "/minio/health/live"); err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	c, err := newClient(Config{Endpoint: "http://" + addr, Region: "us-east-1", Bucket: "bucket", Prefix: "gapura", PathStyle: true, AccessKey: "gapura", SecretKey: "only-for-this-test"})
	must(t, err)
	exercise(t, c)
}

func TestTarget(t *testing.T) {
	c, err := newClient(Config{Endpoint: "https://s3.example.com", Region: "auto", Bucket: "b"})
	must(t, err)
	for _, size := range []int64{0, 1 << 30, 100 << 30, 5 << 40} {
		u := c.Target("k", "id", size)
		if room := u.PartSize * int64(len(u.URLs)); len(u.URLs) > maxParts || room < 2*size || u.PartSize < 5<<20 {
			t.Errorf("%d bytes: %d parts of %d", size, len(u.URLs), u.PartSize)
		}
	}
}

func TestExplainWritesSentences(t *testing.T) {
	_, err := net.Dial("tcp", "127.0.0.1:1")
	for _, err := range []error{err, &net.DNSError{Name: "b.s3.example.com"}, &Error{Status: 403, Code: "AccessDenied"}, &Error{Status: 301, Code: "PermanentRedirect", Region: "eu-west-3"}, context.DeadlineExceeded} {
		if msg := Explain(err).Error(); !strings.HasSuffix(msg, ".") || strings.Contains(msg, "%!") {
			t.Error(msg)
		}
	}
	if !errors.Is(Explain(context.Canceled), context.Canceled) {
		t.Error("cancellation is not an answer of the storage")
	}
}
