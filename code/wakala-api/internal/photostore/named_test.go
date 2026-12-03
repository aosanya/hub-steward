package photostore

import (
	"context"
	"errors"
	"testing"
)

func TestAPictureCanBeNamedOnlyByItsCreator(t *testing.T) {
	store, _ := mount(t)
	id, err := store.Save(context.Background(), "u-1", Photo{Name: "p.jpg", Content: encodeJPEG(t, noisyImage(40, 30, 255))})
	if err != nil {
		t.Fatal(err)
	}
	named, err := store.Name(context.Background(), "u-1", []string{id})
	if err != nil || len(named.FileIDs) != 1 || named.FileIDs[0] != id || len(named.CapturedFileIDs) != 0 {
		t.Fatalf("named = %+v, %v", named, err)
	}
	if _, err := store.Name(context.Background(), "u-2", []string{id}); !errors.Is(err, ErrNotYours) {
		t.Fatalf("a stranger naming it: %v, want ErrNotYours", err)
	}
}

func TestAPictureThatPassedTheTimeAndPlaceCheckIsNamedAsCaptured(t *testing.T) {
	store, _ := mount(t)
	photo := jpegWithExif(t, encodeJPEG(t, noisyImage(40, 30, 255)), timeAndPlacePayload())
	id, err := store.Save(context.Background(), "u-1", Photo{Name: "p.jpg", Content: photo, RequireTimeAndPlace: true})
	if err != nil {
		t.Fatal(err)
	}
	named, err := store.Name(context.Background(), "u-1", []string{id})
	if err != nil || len(named.CapturedFileIDs) != 1 || named.CapturedFileIDs[0] != id {
		t.Fatalf("named = %+v, %v, want the id as captured", named, err)
	}
}
