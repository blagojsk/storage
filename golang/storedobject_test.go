package storage_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

const storedContentType = "image/png"

func TestStoredObjectDefensiveCopying(t *testing.T) {
	t.Run("mutating the slice passed to the constructor does not change the object", func(t *testing.T) {
		source := []byte{1, 2, 3}
		stored := storage.NewStoredObject(source, storedContentType)

		source[0] = 99

		if !bytes.Equal(stored.Bytes(), []byte{1, 2, 3}) {
			t.Errorf("got %v", stored.Bytes())
		}
	})

	t.Run("mutating what Bytes returned does not change the object either", func(t *testing.T) {
		stored := storage.NewStoredObject([]byte{1, 2, 3}, storedContentType)

		stored.Bytes()[0] = 99

		if !bytes.Equal(stored.Bytes(), []byte{1, 2, 3}) {
			t.Errorf("got %v", stored.Bytes())
		}
	})
}

func TestStoredObjectEquality(t *testing.T) {
	a := storage.NewStoredObject([]byte{1, 2, 3}, storedContentType)

	if !a.Equal(storage.NewStoredObject([]byte{1, 2, 3}, storedContentType)) {
		t.Error("equal when content type and bytes match")
	}
	if a.Equal(storage.NewStoredObject([]byte{1, 2, 4}, storedContentType)) {
		t.Error("unequal for different bytes")
	}
	if a.Equal(storage.NewStoredObject([]byte{1, 2, 3}, "image/jpeg")) {
		t.Error("unequal for different content type")
	}
}

func TestStoredObjectToString(t *testing.T) {
	t.Run("contains the size", func(t *testing.T) {
		stored := storage.NewStoredObject([]byte{1, 2, 3}, storedContentType)
		if stored.String() != "StoredObject[contentType=image/png, size=3]" {
			t.Errorf("got %q", stored.String())
		}
	})

	t.Run("does not contain the byte content, however it is formatted", func(t *testing.T) {
		stored := storage.NewStoredObject([]byte("secret bytes"), storedContentType)
		for _, formatted := range []string{
			stored.String(), fmt.Sprintf("%v", stored), fmt.Sprintf("%+v", stored), fmt.Sprintf("%#v", stored),
		} {
			if strings.Contains(formatted, "secret bytes") {
				t.Errorf("%q leaks the bytes", formatted)
			}
		}
	})
}

func TestStoredObjectSize(t *testing.T) {
	if got := storage.NewStoredObject([]byte{1, 2, 3, 4}, storedContentType).Size(); got != 4 {
		t.Errorf("got %d", got)
	}
}

func TestStoredObjectAccessors(t *testing.T) {
	stored := storage.NewStoredObject(nil, storedContentType)
	if stored.Size() != 0 || len(stored.Bytes()) != 0 || stored.ContentType() != storedContentType {
		t.Errorf("a nil slice is an empty object; got %v", stored)
	}
}
