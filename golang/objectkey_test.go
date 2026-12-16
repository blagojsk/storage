package storage_test

import (
	"errors"
	"strings"
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

func TestObjectKeyAccepted(t *testing.T) {
	t.Run("valid keys are accepted", func(t *testing.T) {
		for _, value := range []string{
			"logo",
			"organizations/17/logo",
			"listings/5/9a7f-photo",
			"file.name.png",
			"организации/17/лого",
		} {
			key, err := storage.NewObjectKey(value)
			if err != nil {
				t.Errorf("%q: %v", value, err)
			}
			if key.Value() != value {
				t.Errorf("%q: Value() = %q", value, key.Value())
			}
		}
	})

	t.Run("a key at the maximum length is accepted", func(t *testing.T) {
		value := strings.Repeat("a", storage.MaxKeyLength)
		key, err := storage.NewObjectKey(value)
		if err != nil {
			t.Fatal(err)
		}
		if len(key.Value()) != storage.MaxKeyLength {
			t.Errorf("length = %d", len(key.Value()))
		}
	})

	t.Run(`".." INSIDE a segment is fine - only a whole segment is traversal`, func(t *testing.T) {
		key, err := storage.NewObjectKey("a/..b/c")
		if err != nil || key.Value() != "a/..b/c" {
			t.Errorf("got %v, %v", key, err)
		}
	})

	t.Run("length is counted in UTF-16 code units, as Java counts chars", func(t *testing.T) {
		// 512 supplementary characters are 1024 code units; one more is over the limit.
		if _, err := storage.NewObjectKey(strings.Repeat("😀", 512)); err != nil {
			t.Errorf("1024 units: %v", err)
		}
		if _, err := storage.NewObjectKey(strings.Repeat("😀", 513)); err == nil {
			t.Error("1026 units were accepted")
		}
	})

	t.Run("a no-break space is not whitespace to Java's isBlank, so it is not a blank segment", func(t *testing.T) {
		if _, err := storage.NewObjectKey("a/ /b"); err != nil {
			t.Error(err)
		}
	})
}

func TestObjectKeyRejected(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		want  string
	}{
		{"empty value", "", "empty"},
		{"too long value", strings.Repeat("a", storage.MaxKeyLength+1), "1024"},
		{"leading slash", "/logo", "start with '/'"},
		{"backslash anywhere", `a\b`, "backslash"},
		{"control character", "a\nb", "control characters"},
		{"a C1 control character", "a\u0085b", "control characters"},
		{"dot dot segment", "a/../b", "'.' or '..'"},
		{"dot segment", "a/./b", "'.' or '..'"},
		{"empty segment", "a//b", "empty or whitespace-only segment"},
		{"whitespace-only segment", "a/ /b", "empty or whitespace-only segment"},
		{"a Unicode space-only segment", "a/ /b", "empty or whitespace-only segment"},
		{"trailing slash", "listings/5/", "empty or whitespace-only segment"},
		{"bytes that are not UTF-8", "a/\xff/b", "UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := storage.NewObjectKey(tc.value)
			if err == nil {
				t.Fatal("accepted")
			}
			if !errors.Is(err, storage.ErrInvalidKey) {
				t.Errorf("%v does not match ErrInvalidKey", err)
			}
			if errors.Is(err, storage.ErrStorage) {
				t.Errorf("%v matches ErrStorage, but a bad key is a programming error", err)
			}
			var invalid *storage.InvalidKeyError
			if !errors.As(err, &invalid) || !strings.Contains(invalid.Message, tc.want) {
				t.Errorf("message %q does not contain %q", err, tc.want)
			}
		})
	}

	t.Run("the control character message names the code point", func(t *testing.T) {
		_, err := storage.NewObjectKey("a\nb")
		if err == nil || !strings.Contains(err.Error(), "U+000A") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("MustObjectKey panics on a bad key", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("did not panic")
			}
		}()
		storage.MustObjectKey("/logo")
	})
}

func TestObjectKeyJoin(t *testing.T) {
	t.Run("joins segments with a slash", func(t *testing.T) {
		key, err := storage.JoinObjectKey("listings", "5", "photo")
		if err != nil || key.Value() != "listings/5/photo" {
			t.Errorf("got %v, %v", key, err)
		}
		if storage.MustJoinObjectKey("listings", "5").Value() != "listings/5" {
			t.Error("MustJoinObjectKey")
		}
	})

	t.Run("a segment carrying its own '/' still passes through the full validation", func(t *testing.T) {
		_, err := storage.JoinObjectKey("a", "../b")
		if err == nil || !strings.Contains(err.Error(), "'.' or '..'") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("zero segments is refused", func(t *testing.T) {
		_, err := storage.JoinObjectKey()
		if err == nil || !strings.Contains(err.Error(), "at least one segment") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("MustJoinObjectKey panics on a bad segment", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("did not panic")
			}
		}()
		storage.MustJoinObjectKey("a", "..")
	})
}

func TestObjectKeyPrefix(t *testing.T) {
	if got := storage.MustObjectKey("organizations/17/logo").Prefix(); got != "organizations/17" {
		t.Errorf("a key with a slash: got %q", got)
	}
	if got := storage.MustObjectKey("logo").Prefix(); got != "" {
		t.Errorf("a key with no slash: got %q", got)
	}
}

func TestObjectKeyToStringAndOrdering(t *testing.T) {
	key := storage.MustObjectKey("organizations/17/logo")
	if key.String() != "organizations/17/logo" {
		t.Errorf("String() = %q", key.String())
	}

	a, b := storage.MustObjectKey("a"), storage.MustObjectKey("b")
	if a.Compare(b) >= 0 || b.Compare(a) <= 0 || a.Compare(storage.MustObjectKey("a")) != 0 {
		t.Error("Compare does not order by the underlying value")
	}
	if a.Compare(storage.MustObjectKey("a/b")) >= 0 {
		t.Error("a prefix must sort before the longer key")
	}

	t.Run("orders by UTF-16 code unit like Java: a supplementary character sorts before U+FFFF", func(t *testing.T) {
		supplementary, bmpHigh := storage.MustObjectKey("\U00010000"), storage.MustObjectKey("￿")
		if supplementary.Compare(bmpHigh) >= 0 {
			t.Error("UTF-16 order puts a surrogate pair (D800) before FFFF")
		}
	})

	t.Run("is comparable, so it can be a map key", func(t *testing.T) {
		keys := map[storage.ObjectKey]int{storage.MustObjectKey("a"): 1}
		if keys[storage.MustObjectKey("a")] != 1 {
			t.Error("equal keys are not equal map keys")
		}
	})
}
