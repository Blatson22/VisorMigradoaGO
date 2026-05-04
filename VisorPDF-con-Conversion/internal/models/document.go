package models

import (
	"path/filepath"
	"strings"
	"time"
)

var FileCategories = map[string]string{
	"pdf": "pdf",
	"jpg": "image", "jpeg": "image", "png": "image", "gif": "image",
	"webp": "image", "svg": "image", "bmp": "image", "ico": "image",
	"mp4": "video", "webm": "video", "mov": "video", "avi": "video", "mkv": "video",
	"mp3": "audio", "wav": "audio", "ogg": "audio", "flac": "audio", "aac": "audio", "m4a": "audio",
	"txt": "text", "md": "text", "csv": "text", "json": "text",
	"xml": "text", "yaml": "text", "yml": "text", "log": "text",
	"doc": "office", "docx": "office", "xls": "office", "xlsx": "office",
	"ppt": "office", "pptx": "office", "odt": "office", "ods": "office", "odp": "office",
	"zip": "archive", "rar": "archive", "tar": "archive", "gz": "archive", "7z": "archive",
}

type Document struct {
	ID          int64     `json:"id"`
	Filename    string    `json:"filename"`
	Filepath    string    `json:"filepath"`
	UploadDate  time.Time `json:"upload_date"`
	Size        int64     `json:"size"`
}

func (d Document) Extension() string {
	base := d.Filename
	if i := strings.LastIndex(base, "."); i >= 0 {
		return strings.ToLower(base[i+1:])
	}
	return ""
}

func (d Document) Category() string {
	if c, ok := FileCategories[d.Extension()]; ok {
		return c
	}
	return "other"
}

func (d Document) URLPath() string {
	return "/files/" + filepath.ToSlash(d.Filename)
}
