package godtpl

import (
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// InlineImage embeds a picture inline inside an ODF paragraph.
//
// In ODF, images are stored in the Pictures/ directory inside the ZIP archive
// and referenced from content.xml via <draw:frame>/<draw:image> elements.
//
// Usage:
//
//	img, err := godtpl.NewInlineImage(tpl, "logo.png")
//	img.Width = "4cm"
//	img.Height = "2cm"
//	context["logo"] = img
//
// In the .odt template:
//
//	{{ .logo }}
type InlineImage struct {
	tpl    *Template
	data   []byte
	ext    string
	Width  string // ODF length string, e.g. "5cm", "2in", "96pt"
	Height string
	Anchor string // text:anchor-type; defaults to "as-char" (inline)
}

// NewInlineImage creates an InlineImage by reading the file at path.
func NewInlineImage(tpl *Template, path string) (*InlineImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("godtpl: reading image %q: %w", path, err)
	}
	ext := ""
	if dot := strings.LastIndex(path, "."); dot >= 0 {
		ext = strings.ToLower(path[dot+1:])
	}
	return &InlineImage{tpl: tpl, data: data, ext: ext, Anchor: "as-char"}, nil
}

// NewInlineImageFromReader creates an InlineImage from an io.Reader.
// ext is the file extension without the leading dot (e.g. "png").
func NewInlineImageFromReader(tpl *Template, r io.Reader, ext string) (*InlineImage, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("godtpl: reading image from reader: %w", err)
	}
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	return &InlineImage{tpl: tpl, data: data, ext: ext, Anchor: "as-char"}, nil
}

func (img *InlineImage) buildXML() string {
	ext := img.ext
	if ext == "" {
		ext = "png"
	}
	hash := md5.Sum(img.data)
	name := fmt.Sprintf("odttpl_%x.%s", hash[:6], ext)
	// Register the image bytes into the template's extra-image store.
	img.tpl.extraImages[name] = img.data

	width, height := img.resolveSize()
	var sizeAttrs string
	if width != "" {
		sizeAttrs += fmt.Sprintf(` svg:width="%s"`, width)
	}
	if height != "" {
		sizeAttrs += fmt.Sprintf(` svg:height="%s"`, height)
	}

	anchor := img.Anchor
	if anchor == "" {
		anchor = "as-char"
	}
	frameName := strings.TrimSuffix(name, "."+ext)

	return fmt.Sprintf(
		`<draw:frame draw:name="%s" text:anchor-type="%s"%s draw:z-index="0">`+
			`<draw:image xlink:href="Pictures/%s" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/>`+
			`</draw:frame>`,
		frameName, anchor, sizeAttrs, name,
	)
}

// String implements fmt.Stringer. Called by text/template during rendering.
func (img *InlineImage) String() string {
	return img.buildXML()
}

type imageSize struct {
	width  int
	height int
}

func getImageSize(data []byte) (imageSize, bool) {
	if len(data) < 24 {
		return imageSize{}, false
	}
	if string(data[:8]) == "\x89PNG\r\n\x1a\n" {
		return imageSize{
			width:  int(binary.BigEndian.Uint32(data[16:20])),
			height: int(binary.BigEndian.Uint32(data[20:24])),
		}, true
	}
	if string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a" {
		return imageSize{
			width:  int(binary.LittleEndian.Uint16(data[6:8])),
			height: int(binary.LittleEndian.Uint16(data[8:10])),
		}, true
	}
	if len(data) >= 26 && string(data[:2]) == "BM" {
		return imageSize{
			width:  absInt(int(int32(binary.LittleEndian.Uint32(data[18:22])))),
			height: absInt(int(int32(binary.LittleEndian.Uint32(data[22:26])))),
		}, true
	}
	if len(data) >= 4 && data[0] == 0xff && data[1] == 0xd8 {
		for i := 2; i+9 <= len(data); {
			if data[i] != 0xff {
				break
			}
			marker := data[i+1]
			if marker == 0xc0 || marker == 0xc1 || marker == 0xc2 {
				return imageSize{
					width:  int(binary.BigEndian.Uint16(data[i+7 : i+9])),
					height: int(binary.BigEndian.Uint16(data[i+5 : i+7])),
				}, true
			}
			if i+4 > len(data) {
				break
			}
			segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
			if segLen <= 0 {
				break
			}
			i += 2 + segLen
		}
	}
	return imageSize{}, false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func parseLength(s string) (float64, string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, "", false
	}
	idx := 0
	for idx < len(s) && ((s[idx] >= '0' && s[idx] <= '9') || s[idx] == '.') {
		idx++
	}
	if idx == 0 || idx == len(s) {
		return 0, "", false
	}
	val, err := strconv.ParseFloat(s[:idx], 64)
	if err != nil {
		return 0, "", false
	}
	return val, strings.ToLower(strings.TrimSpace(s[idx:])), true
}

func formatLength(value float64) string {
	return strconv.FormatFloat(value, 'f', 4, 64)
}

func trimLength(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

func (img *InlineImage) resolveSize() (string, string) {
	width, height := img.Width, img.Height
	if width != "" && height != "" {
		return width, height
	}
	if width == "" && height == "" {
		return "", ""
	}
	size, ok := getImageSize(img.data)
	if !ok || size.width == 0 || size.height == 0 {
		return width, height
	}
	aspect := float64(size.width) / float64(size.height)
	if width != "" {
		if value, unit, ok := parseLength(width); ok {
			computed := trimLength(formatLength(value / aspect))
			return width, computed + unit
		}
		return width, height
	}
	if value, unit, ok := parseLength(height); ok {
		computed := trimLength(formatLength(value * aspect))
		return computed + unit, height
	}
	return width, height
}
