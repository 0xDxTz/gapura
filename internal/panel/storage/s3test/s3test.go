// Package s3test is a small S3 server for tests. It checks every signature
// from what arrives on the wire, and is as strict about multipart uploads as
// the strictest real storage.
package s3test

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	Access = "test-access"
	Secret = "test/secret+key"
	Region = "eu-test-1"
	Bucket = "bucket"
)

type Server struct {
	URL     string
	http    *httptest.Server
	mu      sync.Mutex
	objects map[string][]byte
	uploads map[string]*upload
	next    int
	fail    func(w http.ResponseWriter, r *http.Request) bool
}

type upload struct {
	key   string
	parts map[int][]byte
}

func New() *Server {
	s := &Server{objects: map[string][]byte{}, uploads: map[string]*upload{}}
	s.http = httptest.NewServer(s)
	s.URL = s.http.URL
	return s
}

func (s *Server) Close() { s.http.CloseClientConnections(); s.http.Close() }

// SetFail has f answer requests instead of the server when it returns true.
func (s *Server) SetFail(f func(w http.ResponseWriter, r *http.Request) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = f
}

// Keys lists the stored objects.
func (s *Server) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := []string{}
	for k := range s.objects {
		list = append(list, k)
	}
	slices.Sort(list)
	return list
}

// Uploads counts the unfinished multipart uploads.
func (s *Server) Uploads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.uploads)
}

// Object returns the content of an object, to look at or to damage.
func (s *Server) Object(key string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.objects[key]
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	w.WriteHeader(status)
	fmt.Fprintf(w, "<?xml version=\"1.0\"?><Error><Code>%s</Code><Message>%s</Message></Error>", code, msg)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	s.mu.Lock()
	instead := s.fail
	s.mu.Unlock()
	if instead != nil && instead(w, r) {
		return
	}
	if code, msg := check(r, body); code != "" {
		fail(w, http.StatusForbidden, code, msg)
		return
	}
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if bucket != Bucket {
		fail(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist")
		return
	}
	q := r.URL.Query()
	s.mu.Lock()
	defer s.mu.Unlock()
	up := s.uploads[q.Get("uploadId")]
	if q.Has("uploadId") && (up == nil || up.key != key) {
		fail(w, http.StatusNotFound, "NoSuchUpload", "The specified upload does not exist")
		return
	}
	switch {
	case r.Method == "GET" && q.Has("uploads"):
		fmt.Fprint(w, "<ListMultipartUploadsResult>")
		for id, u := range s.uploads {
			if strings.HasPrefix(u.key, q.Get("prefix")) {
				fmt.Fprintf(w, "<Upload><Key>%s</Key><UploadId>%s</UploadId></Upload>", u.key, id)
			}
		}
		fmt.Fprint(w, "</ListMultipartUploadsResult>")
	case r.Method == "POST" && q.Has("uploads"):
		s.next++
		id := fmt.Sprintf("upload/%d+=", s.next)
		s.uploads[id] = &upload{key: key, parts: map[int][]byte{}}
		fmt.Fprintf(w, "<InitiateMultipartUploadResult><UploadId>%s</UploadId></InitiateMultipartUploadResult>", id)
	case r.Method == "PUT" && up != nil:
		n, _ := strconv.Atoi(q.Get("partNumber"))
		up.parts[n] = body
		w.Header().Set("ETag", tag(body))
	case r.Method == "POST" && up != nil:
		s.complete(w, q.Get("uploadId"), up, body)
	case r.Method == "DELETE" && up != nil:
		delete(s.uploads, q.Get("uploadId"))
		w.WriteHeader(http.StatusNoContent)
	case r.Method == "PUT":
		s.objects[key] = body
		w.Header().Set("ETag", tag(body))
	case r.Method == "DELETE":
		delete(s.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		b, ok := s.objects[key]
		if !ok {
			fail(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
			return
		}
		if v := q.Get("response-content-disposition"); v != "" {
			w.Header().Set("Content-Disposition", v)
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
	}
}

func tag(b []byte) string { return fmt.Sprintf("%q", hex.EncodeToString(md5sum(b))) }

func md5sum(b []byte) []byte { h := md5.Sum(b); return h[:] }

func (s *Server) complete(w http.ResponseWriter, id string, up *upload, body []byte) {
	var req struct {
		Part []struct {
			PartNumber int
			ETag       string
		}
	}
	if xml.Unmarshal(body, &req) != nil || len(req.Part) == 0 {
		fail(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed")
		return
	}
	var all []byte
	for i, p := range req.Part {
		b, ok := up.parts[p.PartNumber]
		if !ok || p.ETag != tag(b) || p.PartNumber != i+1 {
			fail(w, http.StatusOK, "InvalidPart", "One or more of the specified parts could not be found.")
			return
		}
		if i < len(req.Part)-1 && (len(b) < 5<<20 || len(b) != len(up.parts[1])) {
			fail(w, http.StatusBadRequest, "EntityTooSmall", "All parts but the last must have the same size of at least 5 MiB.")
			return
		}
		all = append(all, b...)
	}
	delete(s.uploads, id)
	s.objects[up.key] = all
	fmt.Fprint(w, "<CompleteMultipartUploadResult/>")
}

// check verifies the signature in the header or in the query.
func check(r *http.Request, body []byte) (code, msg string) {
	raw := r.URL.RawQuery
	var credential, names, given, date, payload string
	if auth := r.Header.Get("Authorization"); auth != "" {
		for f := range strings.SplitSeq(strings.TrimPrefix(auth, "AWS4-HMAC-SHA256 "), ", ") {
			k, v, _ := strings.Cut(f, "=")
			switch k {
			case "Credential":
				credential = v
			case "SignedHeaders":
				names = v
			case "Signature":
				given = v
			}
		}
		date, payload = r.Header.Get("X-Amz-Date"), r.Header.Get("X-Amz-Content-Sha256")
		if h := sha256.Sum256(body); payload != hex.EncodeToString(h[:]) {
			return "XAmzContentSHA256Mismatch", "The provided header does not match what was computed."
		}
	} else {
		q := r.URL.Query()
		credential, names, given = q.Get("X-Amz-Credential"), q.Get("X-Amz-SignedHeaders"), q.Get("X-Amz-Signature")
		date, payload = q.Get("X-Amz-Date"), "UNSIGNED-PAYLOAD"
		raw, _, _ = strings.Cut(raw, "&X-Amz-Signature=")
		valid, _ := strconv.Atoi(q.Get("X-Amz-Expires"))
		at, err := time.Parse("20060102T150405Z", date)
		if err != nil || valid < 1 || valid > 604800 || time.Now().After(at.Add(time.Duration(valid)*time.Second)) {
			return "AccessDenied", "Request has expired"
		}
	}
	id, scope, _ := strings.Cut(credential, "/")
	if id != Access {
		return "InvalidAccessKeyId", "The AWS Access Key Id you provided does not exist in our records."
	}
	at, err := time.Parse("20060102T150405Z", date)
	if err != nil || scope != at.Format("20060102")+"/"+Region+"/s3/aws4_request" {
		return "AuthorizationHeaderMalformed", "The region is wrong; expecting '" + Region + "'"
	}
	params := strings.Split(raw, "&")
	slices.Sort(params)
	path, _, _ := strings.Cut(r.RequestURI, "?")
	canonical := r.Method + "\n" + path + "\n" + strings.Join(params, "&") + "\n"
	for n := range strings.SplitSeq(names, ";") {
		v := r.Header.Get(n)
		if n == "host" {
			v = r.Host
		}
		canonical += n + ":" + strings.TrimSpace(v) + "\n"
	}
	canonical += "\n" + names + "\n" + payload
	h := sha256.Sum256([]byte(canonical))
	key := []byte("AWS4" + Secret)
	for _, s := range []string{at.Format("20060102"), Region, "s3", "aws4_request", "AWS4-HMAC-SHA256\n" + date + "\n" + scope + "\n" + hex.EncodeToString(h[:])} {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(s))
		key = m.Sum(nil)
	}
	if given != hex.EncodeToString(key) {
		return "SignatureDoesNotMatch", "The request signature we calculated does not match the signature you provided."
	}
	return "", ""
}
