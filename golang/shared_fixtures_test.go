package storage_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	storage "github.com/blagojsk/storage/golang"
)

func readJSON(t testing.TB, name string, into any) {
	t.Helper()
	if err := json.Unmarshal(readFixture(t, name), into); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

type keyCase struct {
	Key      *string  `json:"key"`
	Repeat   string   `json:"repeat"`
	Times    int      `json:"times"`
	Segments []string `json:"segments"`
	Message  string   `json:"message"`
	Prefix   string   `json:"prefix"`
}

func (c keyCase) value() string {
	if c.Key != nil {
		return *c.Key
	}
	return strings.Repeat(c.Repeat, c.Times)
}

func TestObjectKeysSharedWithJava(t *testing.T) {
	var fixture struct {
		Valid    []json.RawMessage `json:"valid"`
		Invalid  []keyCase         `json:"invalid"`
		Join     []keyCase         `json:"join"`
		Prefix   []keyCase         `json:"prefix"`
		Ordering []string          `json:"ordering"`
	}
	readJSON(t, "object-keys.json", &fixture)

	for _, raw := range fixture.Valid {
		var c keyCase
		if raw[0] == '"' {
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				t.Fatal(err)
			}
			c.Key = &s
		} else if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		if key, err := storage.NewObjectKey(c.value()); err != nil || key.Value() != c.value() {
			t.Errorf("a valid key %q was refused: %v", c.value(), err)
		}
	}
	for _, c := range fixture.Invalid {
		_, err := storage.NewObjectKey(c.value())
		var invalid *storage.InvalidKeyError
		if !errors.As(err, &invalid) || !errors.Is(err, storage.ErrInvalidKey) || err.Error() != c.Message {
			t.Errorf("key %q: got %v, want %q", c.value(), err, c.Message)
		}
	}
	for _, c := range fixture.Join {
		key, err := storage.JoinObjectKey(c.Segments...)
		if c.Message != "" {
			if err == nil || err.Error() != c.Message {
				t.Errorf("join %q: got %v, want %q", c.Segments, err, c.Message)
			}
			continue
		}
		if err != nil || key.Value() != *c.Key {
			t.Errorf("join %q: got %v, %v", c.Segments, key, err)
		}
	}
	for _, c := range fixture.Prefix {
		if got := storage.MustObjectKey(*c.Key).Prefix(); got != c.Prefix {
			t.Errorf("prefix of %q: got %q, want %q", *c.Key, got, c.Prefix)
		}
	}
	keys := make([]storage.ObjectKey, len(fixture.Ordering))
	for i, value := range fixture.Ordering {
		keys[i] = storage.MustObjectKey(value)
	}
	for i := 1; i < len(keys); i++ {
		if keys[i-1].Compare(keys[i]) >= 0 || keys[i].Compare(keys[i-1]) <= 0 {
			t.Errorf("%q must order before %q", keys[i-1], keys[i])
		}
	}
	shuffled := slices.Clone(keys)
	slices.Reverse(shuffled)
	slices.SortFunc(shuffled, storage.ObjectKey.Compare)
	if !slices.Equal(shuffled, keys) {
		t.Errorf("sorted %v, want %v", shuffled, keys)
	}
}

type uploadCase struct {
	Name  string `json:"name"`
	File  string `json:"file"`
	Hex   string `json:"hex"`
	PadTo int    `json:"padTo"`
	Rule  struct {
		Allowed          []string `json:"allowed"`
		MaxBytes         int64    `json:"maxBytes"`
		MinLongEdge      int      `json:"minLongEdge"`
		MaxDecodedPixels *int64   `json:"maxDecodedPixels"`
	} `json:"rule"`
	Expect struct {
		Accepted *struct {
			Format      string `json:"format"`
			ContentType string `json:"contentType"`
			Size        int    `json:"size"`
			Width       int    `json:"width"`
			Height      int    `json:"height"`
		} `json:"accepted"`
		Rejected *struct {
			Reason  string `json:"reason"`
			Format  string `json:"format"`
			Message string `json:"message"`
		} `json:"rejected"`
	} `json:"expect"`
}

func (c uploadCase) data(t *testing.T) []byte {
	t.Helper()
	if c.File != "" {
		return readFixture(t, c.File)
	}
	data, err := hex.DecodeString(c.Hex)
	if err != nil {
		t.Fatal(err)
	}
	if c.PadTo > len(data) {
		data = append(data, make([]byte, c.PadTo-len(data))...)
	}
	return data
}

func formatByName(t *testing.T, name string) storage.UploadFormat {
	t.Helper()
	for _, format := range storage.AllUploadFormats() {
		if format.String() == name {
			return format
		}
	}
	t.Fatalf("no format named %s", name)
	return 0
}

func TestUploadInspectionSharedWithJava(t *testing.T) {
	var cases []uploadCase
	readJSON(t, "uploads.json", &cases)
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			allowed := make([]storage.UploadFormat, 0, len(c.Rule.Allowed))
			for _, name := range c.Rule.Allowed {
				allowed = append(allowed, formatByName(t, name))
			}
			pixels := storage.DefaultMaxDecodedPixels
			if c.Rule.MaxDecodedPixels != nil {
				pixels = *c.Rule.MaxDecodedPixels
			}
			rule, err := storage.NewUploadRule(allowed, c.Rule.MaxBytes, c.Rule.MinLongEdge, pixels)
			if err != nil {
				t.Fatal(err)
			}
			upload, err := storage.NewUploadInspector(rule).Inspect(c.data(t))
			if want := c.Expect.Accepted; want != nil {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if upload.Format.String() != want.Format || upload.ContentType() != want.ContentType ||
					upload.Size != want.Size || upload.Width != want.Width || upload.Height != want.Height {
					t.Errorf("got %+v, want %+v", upload, *want)
				}
				return
			}
			want := c.Expect.Rejected
			var rejected *storage.UploadRejectedError
			if !errors.As(err, &rejected) {
				t.Fatalf("accepted or wrong error: %v", err)
			}
			if rejected.Reason.String() != want.Reason || rejected.Format.String() != want.Format ||
				rejected.Message != want.Message {
				t.Errorf("got %s %s %q, want %s %s %q",
					rejected.Reason, rejected.Format, rejected.Message, want.Reason, want.Format, want.Message)
			}
		})
	}
}

type modeCase struct {
	Name      string `json:"name"`
	WithS3    bool   `json:"withS3"`
	Mode      string `json:"mode"`
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
	Expect    string `json:"expect"`
	Message   string `json:"message"`
	MessageGo string `json:"messageGo"`
	S3        struct {
		Endpoint          string `json:"endpoint"`
		Region            string `json:"region"`
		Bucket            string `json:"bucket"`
		PresignTTLSeconds *int64 `json:"presignTtlSeconds"`
	} `json:"s3"`
}

// sharedModeCases is the mode decision matrix both languages read.
func sharedModeCases(t testing.TB, withS3 bool) []modeCase {
	t.Helper()
	var all []modeCase
	readJSON(t, "modes.json", &all)
	var selected []modeCase
	for _, c := range all {
		if c.WithS3 == withS3 {
			selected = append(selected, c)
		}
	}
	return selected
}

func (c modeCase) properties(t testing.TB) storage.Properties {
	t.Helper()
	props := storage.DefaultProperties()
	if c.Mode != "" {
		mode, err := storage.ParseMode(c.Mode)
		if err != nil {
			t.Fatal(err)
		}
		props.Mode = mode
	}
	props.S3.AccessKey, props.S3.SecretKey = c.AccessKey, c.SecretKey
	props.S3.Endpoint, props.S3.Region, props.S3.Bucket = c.S3.Endpoint, c.S3.Region, c.S3.Bucket
	if c.S3.PresignTTLSeconds != nil {
		props.S3.PresignTTL = time.Duration(*c.S3.PresignTTLSeconds) * time.Second
	}
	return props
}

func TestModeMatrixSharedWithJava(t *testing.T) {
	for _, c := range sharedModeCases(t, false) {
		t.Run(c.Name, func(t *testing.T) {
			built, err := storage.FallbackStorage(c.properties(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
			var message string
			switch c.Expect {
			case "startup-failure":
				var unavailable *storage.StorageUnavailableError
				if !errors.As(err, &unavailable) || built != nil {
					t.Fatalf("got %v, %v", built, err)
				}
				message = err.Error()
			case "unavailable":
				unavailableStorage, ok := built.(*storage.UnavailableObjectStorage)
				if err != nil || !ok {
					t.Fatalf("got %T, %v", built, err)
				}
				_, err = unavailableStorage.Exists(context.Background(), storage.MustObjectKey("k"))
				message = err.Error()
			default:
				t.Fatalf("unknown expectation %s", c.Expect)
			}
			if want := c.want(); message != want {
				t.Errorf("message %q, want %q", message, want)
			}
		})
	}
}

func (c modeCase) want() string {
	if c.MessageGo != "" {
		return c.MessageGo
	}
	return c.Message
}
