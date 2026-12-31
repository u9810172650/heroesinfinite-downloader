package site

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"strings"
)

// partialFile receives a download, and resumes it after an interruption when the server allows it.
type partialFile struct {
	file     *os.File
	download Download

	name      string
	offset    int64
	validator string // ETag or date of the received part, so as to never mix two versions of a file
}

func (p *partialFile) prepare(header http.Header, previous error) {
	header.Set("Accept-Encoding", "identity") // Offsets have to match the bytes that are written
	var status *statusError
	if errors.As(previous, &status) && status.code == http.StatusRequestedRangeNotSatisfiable {
		p.offset = 0
	}
	if p.offset > 0 && p.validator != "" {
		header.Set("Range", fmt.Sprintf("bytes=%d-", p.offset))
		header.Set("If-Range", p.validator)
	}
}

func (p *partialFile) receive(response *http.Response) error {
	contentType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err := p.checkContentType(contentType); err != nil {
		return permanent(err)
	}
	if response.StatusCode == http.StatusPartialContent {
		if p.offset == 0 || !strings.HasPrefix(response.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", p.offset)) {
			p.offset = 0
			return errors.New("server resumed the download at another position")
		}
	} else {
		p.offset = 0
		p.validator = resumeValidator(response.Header)
		p.name = sanitize(p.download.Name)
		if !p.download.Video {
			p.name = responseFilename(p.download, response, contentType)
		}
	}
	if err := p.file.Truncate(p.offset); err != nil {
		return permanent(err)
	}
	if _, err := p.file.Seek(p.offset, io.SeekStart); err != nil {
		return permanent(err)
	}
	written, err := io.Copy(p.file, response.Body)
	p.offset += written
	var diskErr *fs.PathError
	if errors.As(err, &diskErr) {
		return permanent(err)
	}
	return err
}

func (p *partialFile) checkContentType(contentType string) error {
	switch {
	case contentType == "text/html" || contentType == "application/xhtml+xml":
		return errors.New("download endpoint returned an HTML page instead of a file")
	case p.download.Image && !strings.HasPrefix(contentType, "image/"):
		return fmt.Errorf("image URL returned unexpected content type %q", contentType)
	case p.download.Video && !strings.HasPrefix(contentType, "video/") && contentType != "application/octet-stream":
		return fmt.Errorf("video URL returned unexpected content type %q", contentType)
	}
	return nil
}

func resumeValidator(header http.Header) string {
	if etag := header.Get("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
		return etag
	}
	return header.Get("Last-Modified")
}
