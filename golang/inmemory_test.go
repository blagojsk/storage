package storage_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	storage "github.com/blagojsk/storage/golang"
)

var memoryKey = storage.MustObjectKey("listings/5/photo")

func TestInMemoryRoundTrip(t *testing.T) {
	ctx := context.Background()

	t.Run("put then get returns what was stored", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		if err := store.Put(ctx, memoryKey, []byte{1, 2, 3}, "image/png"); err != nil {
			t.Fatal(err)
		}

		stored, err := store.Get(ctx, memoryKey)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(stored.Bytes(), []byte{1, 2, 3}) || stored.ContentType() != "image/png" {
			t.Errorf("got %v", stored)
		}
	})

	t.Run("exists is true once stored", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		_ = store.Put(ctx, memoryKey, []byte{1}, "image/png")
		if exists, err := store.Exists(ctx, memoryKey); err != nil || !exists {
			t.Errorf("got %v, %v", exists, err)
		}
	})

	t.Run("exists is false before anything is stored", func(t *testing.T) {
		if exists, err := storage.NewInMemoryObjectStorage().Exists(ctx, memoryKey); err != nil || exists {
			t.Errorf("got %v, %v", exists, err)
		}
	})

	t.Run("delete removes the object", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		_ = store.Put(ctx, memoryKey, []byte{1}, "image/png")

		if err := store.Delete(ctx, memoryKey); err != nil {
			t.Fatal(err)
		}
		if exists, _ := store.Exists(ctx, memoryKey); exists {
			t.Error("still there")
		}
	})

	t.Run("get on a missing key fails carrying the key", func(t *testing.T) {
		_, err := storage.NewInMemoryObjectStorage().Get(ctx, memoryKey)
		var notFound *storage.ObjectNotFoundError
		if !errors.Is(err, storage.ErrObjectNotFound) || !errors.As(err, &notFound) || notFound.Key != memoryKey {
			t.Errorf("got %v", err)
		}
	})

	t.Run("delete of a missing key is quiet", func(t *testing.T) {
		if err := storage.NewInMemoryObjectStorage().Delete(ctx, memoryKey); err != nil {
			t.Error(err)
		}
	})

	t.Run("put replaces what was there before", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		_ = store.Put(ctx, memoryKey, []byte{1}, "image/png")

		_ = store.Put(ctx, memoryKey, []byte{9, 9}, "image/jpeg")

		stored, _ := store.Get(ctx, memoryKey)
		if !bytes.Equal(stored.Bytes(), []byte{9, 9}) || stored.ContentType() != "image/jpeg" {
			t.Errorf("got %v", stored)
		}
	})

	t.Run("what was put is a copy, so a later change to the slice does not reach the store", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		data := []byte{1, 2, 3}
		_ = store.Put(ctx, memoryKey, data, "image/png")
		data[0] = 99

		stored, _ := store.Get(ctx, memoryKey)
		if stored.Bytes()[0] != 1 {
			t.Error("the store aliases the caller's slice")
		}
	})
}

func TestInMemoryStreamOverload(t *testing.T) {
	ctx := context.Background()

	t.Run("only the declared length is stored, even when the stream carries more", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()

		if err := store.PutStream(ctx, memoryKey, bytes.NewReader([]byte{1, 2, 3, 4, 5}), 3, "image/png"); err != nil {
			t.Fatal(err)
		}

		stored, _ := store.Get(ctx, memoryKey)
		if !bytes.Equal(stored.Bytes(), []byte{1, 2, 3}) {
			t.Errorf("got %v", stored.Bytes())
		}
	})

	t.Run("a stream that ends early is refused", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()

		err := store.PutStream(ctx, memoryKey, bytes.NewReader([]byte{1, 2}), 5, "image/png")

		if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), "ended after 2 bytes, 5 were declared") {
			t.Errorf("got %v", err)
		}
		if store.Size() != 0 {
			t.Error("a short stream must store nothing")
		}
	})

	t.Run("an empty stream with a zero length stores an empty object", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		if err := store.PutStream(ctx, memoryKey, bytes.NewReader(nil), 0, "text/plain"); err != nil {
			t.Fatal(err)
		}
		if stored, _ := store.Get(ctx, memoryKey); stored.Size() != 0 {
			t.Error("not empty")
		}
	})

	t.Run("a negative or oversized length is refused", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		for _, length := range []int64{-1, 1 << 40} {
			err := store.PutStream(ctx, memoryKey, bytes.NewReader(nil), length, "text/plain")
			if !errors.Is(err, storage.ErrInvalidArgument) {
				t.Errorf("length %d: got %v", length, err)
			}
		}
	})

	t.Run("a read failure is returned as it is", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		boom := errors.New("disk fell over")
		err := store.PutStream(ctx, memoryKey, io.MultiReader(bytes.NewReader([]byte{1}), failingReader{boom}), 5, "image/png")
		if !errors.Is(err, boom) {
			t.Errorf("got %v", err)
		}
	})
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

func TestInMemoryPresignGet(t *testing.T) {
	ctx := context.Background()
	presign := func(store *storage.InMemoryObjectStorage, key storage.ObjectKey) string {
		u, err := store.PresignGet(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return u.String()
	}

	t.Run("the default overload uses the constructed ttl", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorageWithTTL(15 * time.Minute)
		if got := presign(store, memoryKey); !strings.Contains(got, "X-Amz-Expires=900") {
			t.Errorf("got %s", got)
		}
	})

	t.Run("the two-argument overload uses the given ttl", func(t *testing.T) {
		u, _ := storage.NewInMemoryObjectStorage().PresignGetFor(ctx, memoryKey, 30*time.Second)
		if !strings.Contains(u.String(), "X-Amz-Expires=30") {
			t.Errorf("got %s", u)
		}
	})

	t.Run("a fractional second rounds toward negative infinity, as Duration.toSeconds does", func(t *testing.T) {
		u, _ := storage.NewInMemoryObjectStorage().PresignGetFor(ctx, memoryKey, 1500*time.Millisecond)
		if !strings.Contains(u.String(), "X-Amz-Expires=1&") {
			t.Errorf("got %s", u)
		}
	})

	t.Run("is stable for the same key and ttl", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		first, _ := store.PresignGetFor(ctx, memoryKey, 5*time.Minute)
		second, _ := store.PresignGetFor(ctx, memoryKey, 5*time.Minute)
		if first.String() != second.String() {
			t.Errorf("%s != %s", first, second)
		}
	})

	t.Run("contains a signature parameter", func(t *testing.T) {
		if got := presign(storage.NewInMemoryObjectStorage(), memoryKey); !strings.Contains(got, "X-Amz-Signature") {
			t.Errorf("got %s", got)
		}
	})

	t.Run("starts with the presign host", func(t *testing.T) {
		if got := presign(storage.NewInMemoryObjectStorage(), memoryKey); !strings.HasPrefix(got, storage.PresignHost) {
			t.Errorf("got %s", got)
		}
	})

	t.Run("a space or a '+' inside a segment is percent-encoded, but the '/' separators survive", func(t *testing.T) {
		key := storage.MustObjectKey("photos/my file+two.png")
		if got := presign(storage.NewInMemoryObjectStorage(), key); !strings.Contains(got, "/photos/my%20file%2Btwo.png") {
			t.Errorf("got %s", got)
		}
	})

	t.Run("encodes as Java's URLEncoder does: '*' is left alone, '~' and non-ASCII are escaped", func(t *testing.T) {
		key := storage.MustObjectKey("a*b/~/лого")
		want := "/a*b/%7E/%D0%BB%D0%BE%D0%B3%D0%BE?"
		if got := presign(storage.NewInMemoryObjectStorage(), key); !strings.Contains(got, want) {
			t.Errorf("got %s, want it to contain %s", got, want)
		}
	})
}

func TestInMemoryInspection(t *testing.T) {
	ctx := context.Background()
	other := storage.MustObjectKey("listings/6/photo")

	t.Run("Keys returns every key currently held, in order", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		_ = store.Put(ctx, other, []byte{2}, "image/png")
		_ = store.Put(ctx, memoryKey, []byte{1}, "image/png")

		keys := store.Keys()
		if len(keys) != 2 || keys[0] != memoryKey || keys[1] != other {
			t.Errorf("got %v", keys)
		}
	})

	t.Run("Keys is a copy", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		_ = store.Put(ctx, memoryKey, []byte{1}, "image/png")

		keys := store.Keys()
		keys[0] = other

		if got := store.Keys(); got[0] != memoryKey {
			t.Error("changing the returned slice reached the store")
		}
	})

	t.Run("Size counts the objects held", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		_ = store.Put(ctx, memoryKey, []byte{1}, "image/png")
		_ = store.Put(ctx, other, []byte{2}, "image/png")
		if store.Size() != 2 {
			t.Errorf("got %d", store.Size())
		}
	})

	t.Run("Clear forgets everything", func(t *testing.T) {
		store := storage.NewInMemoryObjectStorage()
		_ = store.Put(ctx, memoryKey, []byte{1}, "image/png")

		store.Clear()

		if exists, _ := store.Exists(ctx, memoryKey); store.Size() != 0 || exists {
			t.Error("not cleared")
		}
	})
}

func TestInMemoryIsSafeForConcurrentUse(t *testing.T) {
	ctx := context.Background()
	store := storage.NewInMemoryObjectStorage()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key := storage.MustObjectKey(fmt.Sprintf("concurrent/%d", i%4))
			_ = store.Put(ctx, key, []byte{byte(i)}, "image/png")
			_, _ = store.Get(ctx, key)
			_, _ = store.Exists(ctx, key)
			_ = store.Keys()
			_ = store.Delete(ctx, key)
		}()
	}
	wg.Wait()
}
