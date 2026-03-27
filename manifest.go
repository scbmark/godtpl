package godtpl

import (
	"fmt"
	"strings"
)

var extMIME = map[string]string{
	"png":  "image/png",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"gif":  "image/gif",
	"bmp":  "image/bmp",
	"svg":  "image/svg+xml",
	"tiff": "image/tiff",
	"tif":  "image/tiff",
	"webp": "image/webp",
}

func mimeForExt(ext string) string {
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	if m, ok := extMIME[ext]; ok {
		return m
	}
	return "application/octet-stream"
}

func updateManifest(manifestXML string, images map[string][]byte) string {
	if len(images) == 0 {
		return manifestXML
	}
	var entries []string
	for name := range images {
		dot := strings.LastIndex(name, ".")
		ext := ""
		if dot >= 0 {
			ext = name[dot:]
		}
		mime := mimeForExt(ext)
		entries = append(entries, fmt.Sprintf(
			`<manifest:file-entry manifest:full-path="Pictures/%s" manifest:media-type="%s"/>`,
			name, mime,
		))
	}
	return strings.Replace(
		manifestXML,
		"</manifest:manifest>",
		strings.Join(entries, "\n")+"\n</manifest:manifest>",
		1,
	)
}
