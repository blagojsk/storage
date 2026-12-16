package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	storage "github.com/blagojsk/storage/golang"
)

// apiCallTimeout bounds a single call with no retries behind it: long enough for a real store under
// normal load, short enough that a caller waiting on this in a request gets an answer.
const apiCallTimeout = 10 * time.Second

// unknownErrorCode is what the SDK reports when a response carried nothing it could parse as an S3
// error body - a plain 500 from a proxy in front of the store, say. It means "no code", not a code.
const unknownErrorCode = "UnknownError"

// Storage is a storage.ObjectStorage against an S3-compatible store, over the AWS SDK.
//
// The SDK is the SigV4 protocol client, not a commitment to AWS - see Config.Endpoint. What THIS
// type owns is the mapping from the SDK's errors to this library's four, done in exactly one place
// so it cannot differ per method; see mapError.
//
// No retries, and a bounded call timeout. A caller sits in a request waiting on this, so a refused
// connection or a slow store must fail fast with a *storage.StorageUnavailableError rather than
// being retried silently, for tens of seconds, inside a library the caller does not control.
// Whether to retry is the caller's decision, not this one's.
//
// Safe for concurrent use: the underlying clients are, and this type holds no other state.
type Storage struct {
	config     Config
	client     *awss3.Client
	presigner  *awss3.PresignClient
	httpClient *http.Client
	ownsClient bool
	logger     *slog.Logger
}

var _ storage.ObjectStorage = (*Storage)(nil)

// Option customises New.
type Option func(*Storage)

// WithHTTPClient replaces the HTTP client the adapter reaches the store through. The default is a
// client of the adapter's own, which Close releases; one passed here is the caller's, and Close
// leaves it alone. Mostly for tests that need to steer a virtual-hosted address at a local server.
func WithHTTPClient(client *http.Client) Option {
	return func(s *Storage) {
		s.httpClient, s.ownsClient = client, false
	}
}

// WithLogger sets where the adapter's debug lines go. The default is slog.Default().
func WithLogger(logger *slog.Logger) Option {
	return func(s *Storage) { s.logger = logger }
}

// New builds BOTH the S3 client and the presigner from this one config, configured identically -
// same endpoint, region, credentials and addressing style.
//
// That is deliberate and is why there is no constructor taking two pre-built clients instead. A
// SigV4 signature covers the host, so a presigner that disagreed with the client about addressing
// style would mint URLs that fail to verify - and the error a browser shows for that says nothing
// about addressing; it just fails to load the image. Building both from one config is what makes the
// two disagreeing impossible.
func New(config Config, opts ...Option) (*Storage, error) {
	if config.endpoint == nil {
		return nil, invalid("config must come from NewConfig")
	}
	s := &Storage{
		config:     config,
		httpClient: &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()},
		ownsClient: true,
		logger:     slog.Default(),
	}
	for _, opt := range opts {
		opt(s)
	}
	awsConfig := aws.Config{
		Region:      config.region,
		Credentials: credentials.NewStaticCredentialsProvider(config.accessKey, config.secretKey, ""),
		HTTPClient:  s.httpClient,
		// One attempt, no retries.
		Retryer: func() aws.Retryer { return aws.NopRetryer{} },
		// WhenRequired, not the SDK's own default of WhenSupported. That default adds a CRC32
		// checksum - sent as an aws-chunked body with a TRAILING checksum - to every operation that
		// merely SUPPORTS one, a wire feature an arbitrary S3-compatible store is not guaranteed to
		// speak. Every put() here hands the SDK a length-known body already in hand, so with the
		// default off the request is the ordinary one every store this library targets already has to
		// support.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	s.client = awss3.NewFromConfig(awsConfig, func(o *awss3.Options) {
		o.BaseEndpoint = aws.String(config.endpoint.String())
		o.UsePathStyle = config.pathStyle
	})
	s.presigner = awss3.NewPresignClient(s.client)
	return s, nil
}

// Put stores data under key.
func (s *Storage) Put(ctx context.Context, key storage.ObjectKey, data []byte, contentType string) error {
	s.logger.DebugContext(ctx, "Storing bytes", "bytes", len(data), "key", key.String())
	return s.put(ctx, key, bytes.NewReader(data), int64(len(data)), contentType, false)
}

// PutStream stores length bytes from r under key.
//
// A reader that can seek (an *os.File, a *bytes.Reader) is sent as it is. One that cannot is sent
// with an unsigned payload hash, because the SDK would otherwise have to read it twice - once to
// sign it, once to send it - or buffer it, which is the case this method exists to avoid.
func (s *Storage) PutStream(ctx context.Context, key storage.ObjectKey, r io.Reader, length int64, contentType string) error {
	if r == nil {
		return invalid("stream must not be nil")
	}
	if length < 0 {
		return invalid("length must not be negative, was: %d", length)
	}
	s.logger.DebugContext(ctx, "Storing bytes (stream)", "bytes", length, "key", key.String())
	_, seekable := r.(io.ReadSeeker)
	return s.put(ctx, key, r, length, contentType, !seekable)
}

func (s *Storage) put(ctx context.Context, key storage.ObjectKey, body io.Reader, length int64, contentType string, unsignedPayload bool) error {
	ctx, cancel := context.WithTimeout(ctx, apiCallTimeout)
	defer cancel()
	var optFns []func(*awss3.Options)
	if unsignedPayload {
		optFns = append(optFns, func(o *awss3.Options) {
			o.APIOptions = append(o.APIOptions, v4.SwapComputePayloadSHA256ForUnsignedPayloadMiddleware)
		})
	}
	_, err := s.client.PutObject(ctx, &awss3.PutObjectInput{
		Bucket:        aws.String(s.config.bucket),
		Key:           aws.String(key.Value()),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(length),
		Body:          body,
	}, optFns...)
	return s.mapError(key, err)
}

// Get returns the bytes and content type stored under key.
func (s *Storage) Get(ctx context.Context, key storage.ObjectKey) (storage.StoredObject, error) {
	s.logger.DebugContext(ctx, "Reading", "key", key.String())
	ctx, cancel := context.WithTimeout(ctx, apiCallTimeout)
	defer cancel()
	out, err := s.client.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(s.config.bucket),
		Key:    aws.String(key.Value()),
	})
	if err != nil {
		return storage.StoredObject{}, s.mapError(key, err)
	}
	defer func() { _ = out.Body.Close() }()
	data, err := io.ReadAll(out.Body)
	if err != nil {
		return storage.StoredObject{}, s.mapError(key, err)
	}
	// A store that answers 200 with no Content-Type is serving what S3 itself would call
	// binary/octet-stream; the Java adapter fails on the missing value, this one names it.
	contentType := "application/octet-stream"
	if out.ContentType != nil && *out.ContentType != "" {
		contentType = *out.ContentType
	}
	return storage.NewStoredObject(data, contentType), nil
}

// Exists issues a HEAD and answers whether the object is there.
func (s *Storage) Exists(ctx context.Context, key storage.ObjectKey) (bool, error) {
	s.logger.DebugContext(ctx, "Checking existence", "key", key.String())
	ctx, cancel := context.WithTimeout(ctx, apiCallTimeout)
	defer cancel()
	_, err := s.client.HeadObject(ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(s.config.bucket),
		Key:    aws.String(key.Value()),
	})
	err = s.mapError(key, err)
	if errors.Is(err, storage.ErrObjectNotFound) {
		// The port's contract for Exists: answer false rather than propagate, so a caller deciding
		// whether to render a gallery image does not need a branch of its own.
		return false, nil
	}
	return err == nil, err
}

// Delete removes the object, quietly if it is already gone, so a retry after a partial failure is
// safe. Real S3 already answers 204 for a missing key; some S3-compatible stores answer 404 instead,
// and both mean the same thing here: after this call, nothing is there.
func (s *Storage) Delete(ctx context.Context, key storage.ObjectKey) error {
	s.logger.DebugContext(ctx, "Deleting", "key", key.String())
	ctx, cancel := context.WithTimeout(ctx, apiCallTimeout)
	defer cancel()
	_, err := s.client.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(s.config.bucket),
		Key:    aws.String(key.Value()),
	})
	err = s.mapError(key, err)
	if errors.Is(err, storage.ErrObjectNotFound) {
		return nil
	}
	return err
}

// PresignGetFor returns a URL a browser can fetch the object from directly, valid for ttl.
//
// Presigning is a local SigV4 computation over the request, the credentials and the clock - it
// issues no request of its own, so nothing here can fail with a *storage.StorageAccessError or a
// *storage.StorageUnavailableError.
func (s *Storage) PresignGetFor(ctx context.Context, key storage.ObjectKey, ttl time.Duration) (*url.URL, error) {
	if ttl <= 0 {
		return nil, invalid("ttl must be positive, was: %s", ttl)
	}
	presigned, err := s.presigner.PresignGetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(s.config.bucket),
		Key:    aws.String(key.Value()),
	}, awss3.WithPresignExpires(ttl))
	if err != nil {
		return nil, storage.NewStorageError("Could not presign "+key.String()+": "+err.Error(), err)
	}
	return url.Parse(presigned.URL)
}

// PresignGet is PresignGetFor with the lifetime the Config carries.
func (s *Storage) PresignGet(ctx context.Context, key storage.ObjectKey) (*url.URL, error) {
	return s.PresignGetFor(ctx, key, s.config.presignTTL)
}

// Close releases the adapter's own HTTP connections. It is idempotent, and leaves an HTTP client
// that was passed in with WithHTTPClient alone.
func (s *Storage) Close() error {
	if s.ownsClient {
		s.httpClient.CloseIdleConnections()
	}
	return nil
}

// mapError routes every SDK failure through one mapping, so it cannot differ per method:
//
//   - a NoSuchKey or NotFound error becomes *storage.ObjectNotFoundError.
//   - any other response with status 404 becomes one too. Most 404s the SDK can unmarshal come back
//     typed, but not every one does - a store's response the SDK cannot parse an error code from (an
//     empty body, a proxy's own 404 page) falls back to a generic error instead. Both mean the same
//     thing to a caller: nothing is at that key.
//   - any other response becomes *storage.StorageAccessError, carrying the status and error code,
//     which is the only thing that tells a wrong credential apart from a missing bucket from a
//     forbidding policy - see that type on why a 403 is ambiguous by design.
//   - anything that never got an HTTP answer at all - a connection refused, a DNS failure, a timeout
//   - becomes *storage.StorageUnavailableError.
func (s *Storage) mapError(key storage.ObjectKey, err error) error {
	if err == nil {
		return nil
	}
	var noSuchKey *types.NoSuchKey
	var notFound *types.NotFound
	if errors.As(err, &noSuchKey) || errors.As(err, &notFound) {
		return storage.NewObjectNotFoundError(key, err)
	}
	var response *awshttp.ResponseError
	// The SDK wraps transport failures in a ResponseError too; with no HTTP response (status 0) nothing
	// answered.
	if errors.As(err, &response) && response.HTTPStatusCode() != 0 {
		if response.HTTPStatusCode() == http.StatusNotFound {
			return storage.NewObjectNotFoundError(key, err)
		}
		return accessError(response, err)
	}
	return storage.NewStorageUnavailableError(
		fmt.Sprintf("Could not reach the object store at %s: %s", s.config.endpoint, err), err)
}

func accessError(response *awshttp.ResponseError, err error) *storage.StorageAccessError {
	status := response.HTTPStatusCode()
	// The error code is empty when the response carried no body for the SDK to parse an S3 error from -
	// a plain 500 from a proxy in front of the store, say. The SDK would otherwise invent one from the
	// status text (ServiceUnavailable), which the store never said.
	var code string
	var apiError smithy.APIError
	if response.Response != nil && response.Response.ContentLength != 0 &&
		errors.As(err, &apiError) && apiError.ErrorCode() != unknownErrorCode {
		code = apiError.ErrorCode()
	}
	message := fmt.Sprintf("S3 request failed with status %d", status)
	if code != "" {
		message += " (" + code + ")"
	}
	return storage.NewStorageAccessError(message, status, code, err)
}
