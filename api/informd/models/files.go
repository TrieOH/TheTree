package models

import (
	"slices"
	"time"
	"uuid"
)

// @ A file someone answered with.
type File struct {
	ID          uuid.UUID  `json:"id"`
	FormID      *uuid.UUID `json:"form_id"`
	QuestionID  uuid.UUID  `json:"question_id"`
	ResponseID  *uuid.UUID `json:"response_id"`
	Key         string     `json:"-"`
	Name        string     `json:"name"`
	ContentType string     `json:"content_type"`
	// @ In bytes.
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// @ What a file question takes. Left out, it's one file of any kind, up to 10
// @ MB.
type FileRules struct {
	// @ How many files, 1 if left out.
	MaxFiles int `json:"max_files,omitempty" validate:"omitempty,min=1,max=10" example:"1"`
	// @ How large each one can be, 10 if left out.
	MaxMegabytes int `json:"max_megabytes,omitempty" validate:"omitempty,min=1,max=100" example:"10"`
	// @ Any kind, if left out.
	Kinds []FileKind `json:"kinds,omitempty" validate:"max=10"`
}

// @ `image` is a JPEG, PNG, WebP, GIF or HEIC. `document`, `spreadsheet` and
// @ `presentation` are those of Microsoft Office and OpenDocument, and plain
// @ text or CSV.
type FileKind string

const (
	FileImage        FileKind = "image"
	FilePDF          FileKind = "pdf"
	FileDocument     FileKind = "document"
	FileSpreadsheet  FileKind = "spreadsheet"
	FilePresentation FileKind = "presentation"
	FileAudio        FileKind = "audio"
	FileVideo        FileKind = "video"
	FileArchive      FileKind = "archive"
)

// contentTypes are the types a browser gives the files of each kind.
var contentTypes = map[FileKind][]string{
	FileImage: {"image/jpeg", "image/png", "image/webp", "image/gif", "image/heic", "image/heif"},
	FilePDF:   {"application/pdf"},
	FileDocument: {
		"application/msword", "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.oasis.opendocument.text", "text/plain", "application/rtf",
	},
	FileSpreadsheet: {
		"application/vnd.ms-excel", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/vnd.oasis.opendocument.spreadsheet", "text/csv",
	},
	FilePresentation: {
		"application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"application/vnd.oasis.opendocument.presentation",
	},
	FileAudio:   {"audio/mpeg", "audio/mp4", "audio/ogg", "audio/wav", "audio/webm", "audio/aac"},
	FileVideo:   {"video/mp4", "video/webm", "video/quicktime", "video/ogg"},
	FileArchive: {"application/zip", "application/x-7z-compressed", "application/vnd.rar", "application/gzip"},
}

const megabyte = 1 << 20

func (r *FileRules) maxFiles() int {
	if r == nil || r.MaxFiles == 0 {
		return 1
	}
	return r.MaxFiles
}

// Refuses says what is wrong with a file for a question, "" when nothing.
func (r *FileRules) Refuses(contentType string, size int64) (field, message string) {
	most := int64(10)
	if r != nil && r.MaxMegabytes != 0 {
		most = int64(r.MaxMegabytes)
	}
	if size > most*megabyte {
		return "size", "the file is too large for this question"
	}
	if r == nil || len(r.Kinds) == 0 {
		return "", ""
	}
	for _, kind := range r.Kinds {
		if slices.Contains(contentTypes[kind], contentType) {
			return "", ""
		}
	}
	return "content_type", "this question doesn't take that kind of file"
}

func (r *FileRules) unknownKind() bool {
	return r != nil && slices.ContainsFunc(r.Kinds, func(kind FileKind) bool { return contentTypes[kind] == nil })
}

// @ The body of uploadFile.
type UploadFileInput struct {
	// @ The version that is being answered. Left out, it's the current one.
	Version    *int      `json:"version"`
	QuestionID uuid.UUID `json:"question_id" validate:"required"`
	Name       string    `json:"name"        validate:"required,max=255" example:"enrollment.pdf"`
	// @ As the browser says it.
	ContentType string `json:"content_type" validate:"required,max=100" example:"application/pdf"`
	// @ In bytes, exactly.
	Size int64 `json:"size" validate:"required,min=1" example:"48213"`
}

// @ Where to send a file.
type FileUpload struct {
	// @ Answer the question with a list of these.
	FileID uuid.UUID `json:"file_id"`
	// @ Send the file here with `PUT`, and exactly these headers.
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// @ Where to read a file, for a short time. Whoever has the address can, so
// @ don't pass it on.
type FileDownload struct {
	File

	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// @ A picture next to a question or a note.
type Image struct {
	// @ From uploadImage.
	ID uuid.UUID `json:"id" validate:"required"`
	// @ What it shows, for who can't see it.
	Alt string `json:"alt" validate:"max=500" example:"A map of the campus"`
	// @ Where to load it from, for a day. Leave it out when saving.
	URL string `json:"url,omitempty"`
}

// @ The body of uploadImage.
type UploadImageInput struct {
	ContentType string `json:"content_type" validate:"required,oneof=image/jpeg image/png image/webp image/gif" example:"image/png"`
	// @ In bytes, exactly. Up to 10 MB.
	Size int64 `json:"size" validate:"required,min=1,max=10485760" example:"48213"`
}
