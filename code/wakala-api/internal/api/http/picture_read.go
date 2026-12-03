package http

import (
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"time"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/picturereader"
)

const (
	pictureLinkKeyBytes = 32
	pictureLinkLifetime = time.Minute
)

func newPictureLinkKey() []byte {
	key := make([]byte, pictureLinkKeyBytes)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return key
}

func (p *pictureStores) read(w http.ResponseWriter, r *http.Request) {
	instanceID := r.PathValue("instanceID")
	if _, err := admittedRole(r.Context(), p.reg, instanceID); err != nil {
		writeInstanceErr(w, err)
		return
	}
	files, err := p.reg.FileManager(r.Context(), instanceID)
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	directory, err := p.reg.ActorManager(r.Context(), instanceID)
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	reader, err := mwanachamafiles.NewReader(files, picturereader.Check(directory, time.Now), p.linkKey, pictureLinkLifetime)
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	link, err := reader.Link(r.Context(), accounts.IDFromContext(r.Context()), r.PathValue("fileID"), 0)
	if errors.Is(err, mwanachamafiles.ErrFileNotFound) {
		writeErr(w, http.StatusNotFound, "picture not found")
		return
	}
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	version, body, err := reader.Open(r.Context(), link.Token)
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", version.ContentType)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, body)
}
