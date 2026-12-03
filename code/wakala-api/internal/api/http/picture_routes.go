package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/photostore"
)

const (
	pictureKindPhoto  = "photo"
	pictureKindCanvas = "canvas"

	largestNamedPictures = 20
)

type pictureAnswer struct {
	FileID      string `json:"file_id"`
	Kind        string `json:"kind"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Captured    bool   `json:"captured"`
}

type namePicturesRequest struct {
	FileIDs []string `json:"file_ids"`
}

type namedPictures struct {
	FileIDs         []string `json:"file_ids"`
	CapturedFileIDs []string `json:"captured_file_ids"`
}

type pictureStores struct {
	reg        agencies.Registry
	mu         sync.Mutex
	byInstance map[string]*photostore.Store
	linkKey    []byte
}

func registerPictureRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	stores := &pictureStores{reg: reg, byInstance: map[string]*photostore.Store{}, linkKey: newPictureLinkKey()}
	mux.HandleFunc("POST /instances/{instanceID}/pictures", auth.require(stores.upload))
	mux.HandleFunc("POST /instances/{instanceID}/pictures/name", auth.require(stores.name))
	mux.HandleFunc("GET /instances/{instanceID}/pictures/{fileID}", auth.require(stores.read))
}

func isPictureUpload(r *http.Request) bool {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	return r.Method == http.MethodPost && len(parts) == 3 && parts[0] == "instances" && parts[2] == "pictures"
}

func (p *pictureStores) storeFor(ctx context.Context, instanceID string) (*photostore.Store, error) {
	if _, err := admittedRole(ctx, p.reg, instanceID); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if held := p.byInstance[instanceID]; held != nil {
		return held, nil
	}
	files, err := p.reg.FileManager(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	made := photostore.New(files)
	p.byInstance[instanceID] = made
	return made, nil
}

func (p *pictureStores) upload(w http.ResponseWriter, r *http.Request) {
	store, err := p.storeFor(r.Context(), r.PathValue("instanceID"))
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	kind := r.URL.Query().Get("kind")
	capture := r.URL.Query().Get("capture") == "true"
	if kind != pictureKindPhoto && kind != pictureKindCanvas {
		writeErr(w, http.StatusBadRequest, "kind must be photo or canvas")
		return
	}
	if capture && kind != pictureKindPhoto {
		writeErr(w, http.StatusBadRequest, "only a photo can be checked for the time and place it was taken")
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(pictureReadWindow))
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeReadErr(w, err)
		return
	}
	if len(body) == 0 {
		writeErr(w, http.StatusBadRequest, "send the bytes of one picture")
		return
	}
	sniffed := http.DetectContentType(body)
	if !strings.HasPrefix(sniffed, "image/") {
		writeErr(w, http.StatusUnsupportedMediaType, "the bytes are not an image")
		return
	}
	saved, err := store.Put(r.Context(), accounts.IDFromContext(r.Context()), photostore.Photo{
		Name:                kind + pictureExtension(sniffed),
		Content:             body,
		RequireTimeAndPlace: capture,
	})
	if err != nil {
		writePictureErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, pictureAnswer{FileID: saved.FileID, Kind: kind, ContentType: saved.ContentType, Size: saved.Size, Captured: saved.Captured})
}

func (p *pictureStores) name(w http.ResponseWriter, r *http.Request) {
	store, err := p.storeFor(r.Context(), r.PathValue("instanceID"))
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	var in namePicturesRequest
	if err := readJSON(r, &in); err != nil {
		writeReadErr(w, err)
		return
	}
	if len(in.FileIDs) == 0 || len(in.FileIDs) > largestNamedPictures {
		writeErr(w, http.StatusBadRequest, "name between one and twenty pictures")
		return
	}
	named, err := store.Name(r.Context(), accounts.IDFromContext(r.Context()), in.FileIDs)
	if errors.Is(err, photostore.ErrNotYours) {
		writeErr(w, http.StatusNotFound, "picture not found")
		return
	}
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, namedPictures{FileIDs: named.FileIDs, CapturedFileIDs: named.CapturedFileIDs})
}

func writePictureErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, photostore.ErrCannotShrink),
		errors.Is(err, mwanachamafiles.ErrTimeAndPlaceRequired),
		errors.Is(err, mwanachamafiles.ErrUnreadablePhoto):
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, mwanachamafiles.ErrFileTooLarge), errors.Is(err, mwanachamafiles.ErrBytesTooLarge):
		writeErr(w, http.StatusRequestEntityTooLarge, "the picture is larger than the agency accepts")
	default:
		writeInternalErr(w, err)
	}
}

func pictureExtension(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	}
	return ""
}
