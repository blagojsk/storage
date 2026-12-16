package s3_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	storage "github.com/blagojsk/storage/golang"
	"github.com/blagojsk/storage/golang/s3"
)

// These tests assert THE WIRE - the exact request the AWS SDK puts on the socket, and the exact way
// each of the store's answers becomes either a value or one of this library's errors - never a round
// trip through a store that merely echoes what was written. See CLAUDE.md for why: a test that wrote
// with the adapter and read back with the same instance would prove the two agree with each other,
// and nothing about what Hetzner will actually accept. The fake store is a net/http/httptest server
// on loopback; no test reaches a bucket, and none needs Docker or MinIO.

const (
	bucket = "sample-photos"
	// Deliberately has a slash, so every assertion on a request line also proves a multi-segment key
	// survives addressing untouched.
	keyValue = "listings/42/photo.jpg"
	region   = "eu-central-1"
)

var key = storage.MustObjectKey(keyValue)

// recorded is one request as the fake store saw it.
type recorded struct {
	Method     string
	RequestURI string
	Host       string
	Header     http.Header
	Body       []byte
	Length     int64
}

// reply is what the fake store answers a method and path with.
type reply struct {
	Status int
	Header map[string]string
	Body   []byte
}

// fakeStore is an S3 look-alike that answers from a table and records everything it is asked.
type fakeStore struct {
	t      *testing.T
	server *httptest.Server

	mu       sync.Mutex
	stubs    map[string]reply
	requests []recorded
}

func newFakeStore(t *testing.T) *fakeStore {
	t.Helper()
	store := &fakeStore{t: t, stubs: map[string]reply{}}
	store.server = httptest.NewServer(http.HandlerFunc(store.serve))
	t.Cleanup(store.server.Close)
	return store
}

func (f *fakeStore) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, recorded{r.Method, r.RequestURI, r.Host, r.Header.Clone(), body, r.ContentLength})
	stub, ok := f.stubs[r.Method+" "+r.URL.Path]
	if !ok {
		stub, ok = f.stubs[r.Method+" *"]
	}
	f.mu.Unlock()
	if !ok {
		http.Error(w, "no stub", http.StatusTeapot)
		return
	}
	for name, value := range stub.Header {
		w.Header().Set(name, value)
	}
	w.WriteHeader(stub.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(stub.Body)
	}
}

// on stubs a method and path ("*" for any path) with a status, and optionally a body.
func (f *fakeStore) on(method, path string, status int, body ...string) *fakeStore {
	f.mu.Lock()
	defer f.mu.Unlock()
	stub := reply{Status: status, Header: map[string]string{}}
	if len(body) > 0 {
		stub.Body = []byte(body[0])
		stub.Header["Content-Type"] = "application/xml"
	}
	f.stubs[method+" "+path] = stub
	return f
}

func (f *fakeStore) onBytes(method, path, contentType string, body []byte) *fakeStore {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stubs[method+" "+path] = reply{Status: http.StatusOK, Header: map[string]string{"Content-Type": contentType}, Body: body}
	return f
}

func (f *fakeStore) all() []recorded {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recorded(nil), f.requests...)
}

func (f *fakeStore) only() recorded {
	f.t.Helper()
	requests := f.all()
	if len(requests) != 1 {
		f.t.Fatalf("the store saw %d requests, want exactly 1: %+v", len(requests), requests)
	}
	return requests[0]
}

// endpoint is an http://localhost:PORT URL. The client below steers every connection at the fake
// store whatever the host, which is what lets a virtual-hosted address (bucket.localhost) reach it
// on any machine - not every resolver answers for *.localhost.
func (f *fakeStore) endpoint() *url.URL {
	_, port, _ := net.SplitHostPort(f.server.Listener.Addr().String())
	return mustURL("http://localhost:" + port)
}

func (f *fakeStore) httpClient() *http.Client {
	address := f.server.Listener.Addr().String()
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}}
}

func (f *fakeStore) storage(pathStyle bool) *s3.Storage {
	f.t.Helper()
	config, err := s3.NewConfig(f.endpoint(), region, bucket, "AKIAEXAMPLE", "secret")
	if err != nil {
		f.t.Fatal(err)
	}
	return f.storageFor(config.WithPathStyle(pathStyle))
}

func (f *fakeStore) storageFor(config s3.Config) *s3.Storage {
	f.t.Helper()
	store, err := s3.New(config, s3.WithHTTPClient(f.httpClient()))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = store.Close() })
	return store
}

func body() []byte { return []byte("hello") }

func errorXML(code, message string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><Error><Code>` + code + `</Code><Message>` + message +
		`</Message><Key>` + keyValue + `</Key></Error>`
}

func noSuchKeyXML() string { return errorXML("NoSuchKey", "The specified key does not exist.") }

var ctx = context.Background()

// ---- addressing ----

// The SDK adds an x-id query parameter naming the operation; a store ignores it, and it is part of the
// wire, so it is asserted rather than stripped.
func TestVirtualHostedAddressingSendsTheBucketAsAHostPrefix(t *testing.T) {
	fake := newFakeStore(t).on("PUT", "/"+keyValue, 200)

	if err := fake.storage(false).Put(ctx, key, body(), "text/plain"); err != nil {
		t.Fatal(err)
	}

	request := fake.only()
	if request.RequestURI != "/"+keyValue+"?x-id=PutObject" {
		t.Errorf("request line %q", request.RequestURI)
	}
	if !strings.HasPrefix(request.Host, bucket+".") {
		t.Errorf("Host %q does not start with the bucket", request.Host)
	}
}

func TestPathStyleAddressingSendsTheBucketInThePath(t *testing.T) {
	fake := newFakeStore(t).on("PUT", "/"+bucket+"/"+keyValue, 200)

	if err := fake.storage(true).Put(ctx, key, body(), "text/plain"); err != nil {
		t.Fatal(err)
	}

	request := fake.only()
	if request.RequestURI != "/"+bucket+"/"+keyValue+"?x-id=PutObject" {
		t.Errorf("request line %q", request.RequestURI)
	}
	if strings.Contains(request.Host, bucket) {
		t.Errorf("Host %q carries the bucket", request.Host)
	}
}

// ---- put ----

func TestPutSendsTheBodyByteForByteAndTheExactContentType(t *testing.T) {
	fake := newFakeStore(t).on("PUT", "*", 200)
	// Cyrillic bytes prove the body reaches the wire unmangled, not just ASCII bytes that would
	// survive almost any encoding bug.
	data := []byte("Здраво, Акме!")

	if err := fake.storage(false).Put(ctx, key, data, "image/jpeg"); err != nil {
		t.Fatal(err)
	}

	request := fake.only()
	if !bytes.Equal(request.Body, data) {
		t.Errorf("body %q", request.Body)
	}
	if got := request.Header.Get("Content-Type"); got != "image/jpeg" {
		t.Errorf("Content-Type %q", got)
	}
}

func TestPutSendsAnOrdinaryRequest(t *testing.T) {
	// The adapter's own wire promise (see New): no aws-chunked body and no trailing checksum, which
	// an arbitrary S3-compatible store is not guaranteed to speak.
	fake := newFakeStore(t).on("PUT", "*", 200)

	if err := fake.storage(false).Put(ctx, key, body(), "text/plain"); err != nil {
		t.Fatal(err)
	}

	request := fake.only()
	for _, header := range []string{"Content-Encoding", "X-Amz-Trailer", "X-Amz-Decoded-Content-Length"} {
		if got := request.Header.Get(header); got != "" {
			t.Errorf("%s: %q was sent", header, got)
		}
	}
	if got := request.Header.Get("X-Amz-Content-Sha256"); got == "STREAMING-UNSIGNED-PAYLOAD-TRAILER" || strings.HasPrefix(got, "STREAMING-") {
		t.Errorf("a streaming payload was signed: %q", got)
	}
	if !strings.HasPrefix(request.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/") {
		t.Errorf("not SigV4 signed: %q", request.Header.Get("Authorization"))
	}
}

func TestPutFromAStreamSendsTheSameBodyWithTheCorrectContentLength(t *testing.T) {
	data := []byte("streamed onto the wire")

	for name, reader := range map[string]func() io.Reader{
		"a reader that can seek": func() io.Reader { return bytes.NewReader(data) },
		"a reader that cannot":   func() io.Reader { return io.MultiReader(bytes.NewReader(data)) },
	} {
		t.Run(name, func(t *testing.T) {
			fake := newFakeStore(t).on("PUT", "*", 200)

			err := fake.storage(false).PutStream(ctx, key, reader(), int64(len(data)), "application/octet-stream")
			if err != nil {
				t.Fatal(err)
			}

			request := fake.only()
			if !bytes.Equal(request.Body, data) {
				t.Errorf("body %q", request.Body)
			}
			if got := request.Header.Get("Content-Length"); got != strconv.Itoa(len(data)) {
				t.Errorf("Content-Length %q", got)
			}
		})
	}
}

func TestPutStreamRefusesWhatItCannotSend(t *testing.T) {
	fake := newFakeStore(t)
	store := fake.storage(false)

	if err := store.PutStream(ctx, key, nil, 1, "text/plain"); !errors.Is(err, storage.ErrInvalidArgument) {
		t.Errorf("nil reader: got %v", err)
	}
	if err := store.PutStream(ctx, key, bytes.NewReader(nil), -1, "text/plain"); !errors.Is(err, storage.ErrInvalidArgument) {
		t.Errorf("negative length: got %v", err)
	}
	if len(fake.all()) != 0 {
		t.Error("a refused call must not reach the store")
	}
}

// ---- get ----

func TestGetReturnsTheStoredBytesAndTheStoredContentType(t *testing.T) {
	data := []byte("the stored bytes")
	fake := newFakeStore(t).onBytes("GET", "/"+keyValue, "image/jpeg", data)

	stored, err := fake.storage(false).Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(stored.Bytes(), data) || stored.ContentType() != "image/jpeg" {
		t.Errorf("got %v", stored)
	}
}

func TestGetOfAnObjectStoredWithoutAContentTypeNamesTheStoresOwnDefault(t *testing.T) {
	fake := newFakeStore(t)
	fake.stubs["GET /"+keyValue] = reply{Status: 200, Header: map[string]string{"Content-Type": ""}, Body: body()}

	stored, err := fake.storage(false).Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	if stored.ContentType() == "" {
		t.Error("a StoredObject must always carry a content type")
	}
}

// ---- exists ----

func TestExistsIssuesAHeadAndAnswersTrueOnTwoHundred(t *testing.T) {
	fake := newFakeStore(t).on("HEAD", "/"+keyValue, 200)

	exists, err := fake.storage(false).Exists(ctx, key)

	if err != nil || !exists {
		t.Fatalf("got %v, %v", exists, err)
	}
	if request := fake.only(); request.Method != "HEAD" || request.RequestURI != "/"+keyValue {
		t.Errorf("got %s %s", request.Method, request.RequestURI)
	}
}

// ---- delete ----

func TestDeleteIssuesADeleteAndSucceedsOnNoContent(t *testing.T) {
	fake := newFakeStore(t).on("DELETE", "/"+keyValue, 204)

	if err := fake.storage(false).Delete(ctx, key); err != nil {
		t.Fatal(err)
	}

	if request := fake.only(); request.Method != "DELETE" || request.RequestURI != "/"+keyValue+"?x-id=DeleteObject" {
		t.Errorf("got %s %s", request.Method, request.RequestURI)
	}
}

func TestDeletingAMissingKeySucceedsQuietlySoARetryIsSafe(t *testing.T) {
	fake := newFakeStore(t).on("DELETE", "/"+keyValue, 404, noSuchKeyXML())

	if err := fake.storage(false).Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
}

func TestDeletingAMissingKeyWithABareFourOhFourSucceedsQuietly(t *testing.T) {
	fake := newFakeStore(t).on("DELETE", "/"+keyValue, 404)

	if err := fake.storage(false).Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
}

// ---- error mapping ----

func TestGetOnAMissingKeyFailsWithObjectNotFoundCarryingTheKey(t *testing.T) {
	fake := newFakeStore(t).on("GET", "/"+keyValue, 404, noSuchKeyXML())

	_, err := fake.storage(false).Get(ctx, key)

	var notFound *storage.ObjectNotFoundError
	if !errors.Is(err, storage.ErrObjectNotFound) || !errors.As(err, &notFound) || notFound.Key != key {
		t.Errorf("got %v", err)
	}
}

func TestAHeadsBareFourOhFourMakesExistsAnswerFalseNotFail(t *testing.T) {
	// A real HTTP HEAD response carries no body (RFC 9110 section 9.3.2), so this is what a store's
	// HEAD answer to a missing key actually looks like.
	fake := newFakeStore(t).on("HEAD", "/"+keyValue, 404)

	exists, err := fake.storage(false).Exists(ctx, key)

	if err != nil || exists {
		t.Errorf("got %v, %v", exists, err)
	}
}

func TestABareFourOhFourGetWithNoParseableBodyStillBecomesObjectNotFound(t *testing.T) {
	// With no body to read a code from, the SDK cannot type the error, so this is what actually
	// reaches the generic-response branch of the mapping, distinct from the NoSuchKey branch every
	// other 404 test exercises.
	fake := newFakeStore(t).on("GET", "/"+keyValue, 404)

	_, err := fake.storage(false).Get(ctx, key)

	var notFound *storage.ObjectNotFoundError
	if !errors.As(err, &notFound) || notFound.Key != key {
		t.Errorf("got %v", err)
	}
}

func TestAccessDeniedBecomesStorageAccessErrorCarryingTheStatusAndErrorCode(t *testing.T) {
	fake := newFakeStore(t).on("PUT", "/"+keyValue, 403, errorXML("AccessDenied", "Access Denied"))

	err := fake.storage(false).Put(ctx, key, body(), "text/plain")

	var access *storage.StorageAccessError
	if !errors.As(err, &access) || !errors.Is(err, storage.ErrStorageAccess) {
		t.Fatalf("got %v", err)
	}
	if access.StatusCode != 403 || access.ErrorCode != "AccessDenied" {
		t.Errorf("got status %d, code %q", access.StatusCode, access.ErrorCode)
	}
	if access.Error() != "S3 request failed with status 403 (AccessDenied)" {
		t.Errorf("message %q", access.Error())
	}
}

func TestAServerErrorBecomesStorageAccessErrorCarryingStatus500(t *testing.T) {
	fake := newFakeStore(t).on("PUT", "/"+keyValue, 500, errorXML("InternalError", "We encountered an error"))

	err := fake.storage(false).Put(ctx, key, body(), "text/plain")

	var access *storage.StorageAccessError
	if !errors.As(err, &access) || access.StatusCode != 500 {
		t.Errorf("got %v", err)
	}
}

func TestAStatusWithNoParseableErrorBodyStillMapsWithNoErrorCode(t *testing.T) {
	fake := newFakeStore(t).on("PUT", "/"+keyValue, 503)

	err := fake.storage(false).Put(ctx, key, body(), "text/plain")

	var access *storage.StorageAccessError
	if !errors.As(err, &access) {
		t.Fatalf("got %v", err)
	}
	if access.StatusCode != 503 || access.ErrorCode != "" {
		t.Errorf("got status %d, code %q", access.StatusCode, access.ErrorCode)
	}
	if access.Error() != "S3 request failed with status 503" {
		t.Errorf("message %q", access.Error())
	}
}

func TestAConnectionRefusedBecomesStorageUnavailableNamingTheEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close() // the port is now dead
	dead := mustURL("http://127.0.0.1:" + strconv.Itoa(port))
	config, _ := s3.NewConfig(dead, region, bucket, "AKIAEXAMPLE", "secret")
	store, err := s3.New(config.WithPathStyle(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	_, err = store.Exists(ctx, key)

	var unavailable *storage.StorageUnavailableError
	if !errors.As(err, &unavailable) || !errors.Is(err, storage.ErrStorageUnavailable) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), dead.String()) {
		t.Errorf("message %q does not name the endpoint %s", err, dead)
	}
	if unavailable.Unwrap() == nil {
		t.Error("the cause was lost")
	}
}

func TestACancelledContextBecomesStorageUnavailable(t *testing.T) {
	fake := newFakeStore(t).on("GET", "*", 200)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	_, err := fake.storage(false).Get(cancelled, key)

	if !errors.Is(err, storage.ErrStorageUnavailable) || !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestAResponseThatDiesMidBodyBecomesStorageUnavailable(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("short"))
		// returning with 95 bytes owed makes net/http close the connection
	}))
	defer broken.Close()
	config, _ := s3.NewConfig(mustURL(broken.URL), region, bucket, "AKIAEXAMPLE", "secret")
	store, err := s3.New(config.WithPathStyle(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	_, err = store.Get(ctx, key)

	if !errors.Is(err, storage.ErrStorageUnavailable) {
		t.Errorf("got %v", err)
	}
}

// ---- retries ----

func TestARetryableStatusIsAttemptedExactlyOnceRetriesAreOff(t *testing.T) {
	// 503 is precisely what the SDK's default strategy WOULD retry, several times and over several
	// seconds, inside a call a request is waiting on. Asserted on the wire because that is the only
	// place the difference shows: the error a caller sees is the same either way.
	fake := newFakeStore(t).on("PUT", "/"+keyValue, 503)

	err := fake.storage(false).Put(ctx, key, body(), "text/plain")

	if !errors.Is(err, storage.ErrStorageAccess) {
		t.Errorf("got %v", err)
	}
	fake.only()
}

// ---- presigning ----

func queryParams(t *testing.T, u *url.URL) url.Values {
	t.Helper()
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func TestAPresignedUrlCarriesTheAddressingAppropriateHostAndEverySigV4Parameter(t *testing.T) {
	fake := newFakeStore(t)

	u, err := fake.storage(false).PresignGetFor(ctx, key, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(u.Hostname(), bucket+".") {
		t.Errorf("host %q", u.Hostname())
	}
	if u.Path != "/"+keyValue {
		t.Errorf("path %q", u.Path)
	}
	query := queryParams(t, u)
	if query.Get("X-Amz-Expires") != "300" || query.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" {
		t.Errorf("query %v", query)
	}
	for _, name := range []string{"X-Amz-Credential", "X-Amz-Date", "X-Amz-SignedHeaders", "X-Amz-Signature"} {
		if query.Get(name) == "" {
			t.Errorf("%s is missing from %v", name, query)
		}
	}
	// Presigning is pure local computation; it must never touch the network.
	if got := fake.all(); len(got) != 0 {
		t.Errorf("presigning made %d requests", len(got))
	}
}

func TestAPathStylePresignedUrlCarriesTheBucketInThePathNotTheHost(t *testing.T) {
	u, err := newFakeStore(t).storage(true).PresignGetFor(ctx, key, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if u.Path != "/"+bucket+"/"+keyValue {
		t.Errorf("path %q", u.Path)
	}
	if strings.Contains(u.Hostname(), bucket) {
		t.Errorf("host %q", u.Hostname())
	}
}

func TestPresignGetWithNoTtlUsesTheConfigsOwnPresignTTL(t *testing.T) {
	fake := newFakeStore(t)
	config, _ := s3.NewConfig(fake.endpoint(), region, bucket, "AKIAEXAMPLE", "secret")
	config, err := config.WithPresignTTL(2 * time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	u, err := fake.storageFor(config).PresignGet(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := queryParams(t, u).Get("X-Amz-Expires"), fmt.Sprint(int((2 * time.Hour).Seconds())); got != want {
		t.Errorf("X-Amz-Expires = %s, want %s", got, want)
	}
}

func TestPresignedUrlsOfKeysWithSpecialCharactersAreEscapedOnce(t *testing.T) {
	u, err := newFakeStore(t).storage(true).PresignGetFor(ctx, storage.MustObjectKey("photos/my file+two.png"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(u.String(), "/photos/my%20file%2Btwo.png?") {
		t.Errorf("got %s", u)
	}
}

func TestPresigningRefusesANonPositiveTtl(t *testing.T) {
	store := newFakeStore(t).storage(false)
	for _, ttl := range []time.Duration{0, -time.Second} {
		if _, err := store.PresignGetFor(ctx, key, ttl); !errors.Is(err, storage.ErrInvalidArgument) {
			t.Errorf("%s: got %v", ttl, err)
		}
	}
}

func TestPresigningBeyondWhatTheStoreCanSignFailsAsAStorageError(t *testing.T) {
	_, err := newFakeStore(t).storage(false).PresignGetFor(ctx, key, 30*24*time.Hour)

	// The SDK either clamps or refuses a month; if it refuses, the refusal must still be ours.
	if err != nil && !errors.Is(err, storage.ErrStorage) {
		t.Errorf("got %v", err)
	}
}

// ---- lifecycle ----

func TestCloseIsIdempotentAndDoesNotFail(t *testing.T) {
	config, _ := s3.NewConfig(newFakeStore(t).endpoint(), region, bucket, "AKIAEXAMPLE", "secret")
	store, err := s3.New(config)
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Close(); err != nil {
		t.Error(err)
	}
	if err := store.Close(); err != nil {
		t.Error(err)
	}
}

func TestCloseLeavesAClientThatWasPassedInAlone(t *testing.T) {
	fake := newFakeStore(t).on("HEAD", "*", 200)
	client := fake.httpClient()
	config, _ := s3.NewConfig(fake.endpoint(), region, bucket, "AKIAEXAMPLE", "secret")
	store, err := s3.New(config, s3.WithHTTPClient(client))
	if err != nil {
		t.Fatal(err)
	}

	_ = store.Close()

	// The caller's client still works.
	request, _ := http.NewRequest(http.MethodHead, fake.server.URL+"/x", nil)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
}

func TestNewRefusesAConfigThatDidNotComeFromNewConfig(t *testing.T) {
	if _, err := s3.New(s3.Config{}); !errors.Is(err, storage.ErrInvalidArgument) {
		t.Errorf("got %v", err)
	}
}

func TestTheAdapterLogsDebugLinesWithoutTheSecret(t *testing.T) {
	fake := newFakeStore(t).on("PUT", "*", 200).on("DELETE", "*", 204).on("HEAD", "*", 200).on("GET", "*", 200, "x")
	var logged bytes.Buffer
	logger := slogText(&logged)
	config, _ := s3.NewConfig(fake.endpoint(), region, bucket, "AKIAEXAMPLE", "very-secret")
	store, err := s3.New(config, s3.WithHTTPClient(fake.httpClient()), s3.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	_ = store.Put(ctx, key, body(), "text/plain")
	_ = store.PutStream(ctx, key, bytes.NewReader(body()), int64(len(body())), "text/plain")
	_, _ = store.Get(ctx, key)
	_, _ = store.Exists(ctx, key)
	_ = store.Delete(ctx, key)

	for _, want := range []string{"Storing bytes", "Storing bytes (stream)", "Reading", "Checking existence", "Deleting", keyValue} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("the log lacks %q:\n%s", want, logged.String())
		}
	}
	if strings.Contains(logged.String(), "very-secret") {
		t.Error("the secret key was logged")
	}
}
