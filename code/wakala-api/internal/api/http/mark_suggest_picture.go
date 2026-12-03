package http

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

const (
	maxSuggestImage = 3 << 19
	maxSuggestBody  = 3 << 20
	mediaPNG        = "image/png"
	mediaJPEG       = "image/jpeg"
)

var (
	errPictureChoice   = errors.New("send one picture: either a file id or the image")
	errPictureSize     = errors.New("the picture is larger than 1.5 MiB")
	errPictureType     = errors.New("the picture must be a PNG or a JPEG")
	errPictureEncoding = errors.New("the image is not valid base64")
	errPictureMissing  = errors.New("picture not found")
)

type suggestPicture struct {
	FileID    string `json:"file_id"`
	Image     string `json:"image"`
	MediaType string `json:"media_type"`
}

type heldPicture struct {
	media string
	data  string
}

func isMarkSuggest(r *http.Request) bool {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	return r.Method == http.MethodPost && len(parts) == 4 && parts[0] == "instances" && parts[2] == "marking" && parts[3] == "suggest"
}

func (p *pictureStores) suggestPictureOf(ctx context.Context, instanceID, caller string, in suggestPicture) (heldPicture, error) {
	if (in.FileID == "") == (in.Image == "") {
		return heldPicture{}, errPictureChoice
	}
	data, err := p.suggestBytes(ctx, instanceID, caller, in)
	if err != nil {
		return heldPicture{}, err
	}
	media, err := suggestMedia(data, in.MediaType)
	if err != nil {
		return heldPicture{}, err
	}
	return heldPicture{media: media, data: base64.StdEncoding.EncodeToString(data)}, nil
}

func (p *pictureStores) suggestBytes(ctx context.Context, instanceID, caller string, in suggestPicture) ([]byte, error) {
	if in.FileID == "" {
		data, err := base64.StdEncoding.DecodeString(in.Image)
		if err != nil {
			return nil, errPictureEncoding
		}
		return data, nil
	}
	reader, err := p.readerFor(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	link, err := reader.Link(ctx, caller, in.FileID, 0)
	if errors.Is(err, mwanachamafiles.ErrFileNotFound) {
		return nil, errPictureMissing
	}
	if err != nil {
		return nil, err
	}
	_, body, err := reader.Open(ctx, link.Token)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(io.LimitReader(body, maxSuggestImage+1))
}

func suggestMedia(data []byte, stated string) (string, error) {
	if len(data) > maxSuggestImage {
		return "", errPictureSize
	}
	sniffed := http.DetectContentType(data)
	if sniffed != mediaPNG && sniffed != mediaJPEG {
		return "", errPictureType
	}
	if stated != "" && stated != sniffed {
		return "", errPictureType
	}
	return sniffed, nil
}
