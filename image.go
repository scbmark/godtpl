package godtpl

import (
	"crypto/md5"
	"fmt"
	"io"
	"os"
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

	var sizeAttrs string
	if img.Width != "" {
		sizeAttrs += fmt.Sprintf(` svg:width="%s"`, img.Width)
	}
	if img.Height != "" {
		sizeAttrs += fmt.Sprintf(` svg:height="%s"`, img.Height)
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
