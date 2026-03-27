package godtpl

import (
	"archive/zip"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Subdoc wraps an existing .odt file so it can be embedded into a Template.
//
// Create instances via Template.NewSubdoc():
//
//	sd, err := tpl.NewSubdoc("chapter.odt")
//	tpl.Render(map[string]any{"chapter": sd})
//
// In the master template (block-level insertion, strips surrounding <text:p>):
//
//	{{p .chapter }}
//
// Automatic styles from the sub-document are renamed with a unique prefix and
// injected into the master document to avoid collisions.
// Images inside the sub-document are copied into the output archive.
type Subdoc struct {
	tpl *Template

	// Original state – loaded from file, never mutated.
	origBodyXML        string
	origAutoStylesXML  string            // raw content of <office:automatic-styles>
	origAutoStyleNames map[string]bool   // style names defined in the auto-styles block
	origImages         map[string][]byte // "Pictures/foo.png" → bytes

	// Per-render state – reset at the start of each render.
	prefix                string
	renderedBodyXML       string
	renderedImages        map[string][]byte // renamed "Pictures/…" → bytes
	renderedAutoStylesXML string            // renamed styles XML fragment
}

// NewSubdoc creates a new Subdoc associated with tpl.
// If path is non-empty, the ODT file at that path is loaded.
func (t *Template) NewSubdoc(path string) (*Subdoc, error) {
	sd := &Subdoc{
		tpl:        t,
		origImages: make(map[string][]byte),
	}
	if path != "" {
		if err := sd.load(path); err != nil {
			return nil, err
		}
	}
	return sd, nil
}

// load reads an ODT file and extracts body content, auto-styles, and images.
func (sd *Subdoc) load(path string) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("godtpl: opening subdoc %q: %w", path, err)
	}
	defer r.Close()

	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("godtpl: reading %q from subdoc: %w", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}

		switch {
		case f.Name == "content.xml":
			contentXML := string(data)
			sd.origAutoStylesXML = extractAutoStylesInner(contentXML)
			sd.origAutoStyleNames = extractAutoStyleNames(sd.origAutoStylesXML)
			sd.origBodyXML = extractBodyInner(contentXML)
		case strings.HasPrefix(f.Name, "Pictures/"):
			sd.origImages[f.Name] = data
		}
	}
	return nil
}

// ── XML extraction helpers ────────────────────────────────────────────────────

var (
	reAutoStylesInner = regexp.MustCompile(`(?s)<office:automatic-styles[^>]*>(.*?)</office:automatic-styles>`)
	reBodyInner       = regexp.MustCompile(`(?s)<office:text[^>]*>(.*?)</office:text>`)
	reStyleNameDef    = regexp.MustCompile(`\bstyle:name="([^"]+)"`)
)

func extractAutoStylesInner(xml string) string {
	if m := reAutoStylesInner.FindStringSubmatch(xml); len(m) >= 2 {
		return m[1]
	}
	return ""
}

func extractBodyInner(xml string) string {
	if m := reBodyInner.FindStringSubmatch(xml); len(m) >= 2 {
		return m[1]
	}
	return ""
}

// extractAutoStyleNames collects every style:name="..." value from the
// auto-styles block.  These are the names that need to be prefixed.
func extractAutoStyleNames(autoStylesXML string) map[string]bool {
	names := make(map[string]bool)
	for _, m := range reStyleNameDef.FindAllStringSubmatch(autoStylesXML, -1) {
		names[m[1]] = true
	}
	return names
}

// ── Per-render lifecycle ──────────────────────────────────────────────────────

// reset clears per-render state.  Called by Template.Render().
func (sd *Subdoc) reset() {
	sd.prefix = ""
	sd.renderedBodyXML = ""
	sd.renderedImages = nil
	sd.renderedAutoStylesXML = ""
}

// ensureRenamed assigns a unique prefix for this render cycle and renames all
// auto-style references and image paths.  Idempotent within one render.
func (sd *Subdoc) ensureRenamed() {
	if sd.prefix != "" {
		return
	}

	idx := sd.tpl.subdocCounter
	sd.tpl.subdocCounter++
	sd.prefix = fmt.Sprintf("odttpl_sd%d_", idx)

	bodyXML := sd.origBodyXML
	autoStylesXML := sd.origAutoStylesXML

	// Rename style references in body and auto-styles.
	if len(sd.origAutoStyleNames) > 0 {
		reStyleRef := regexp.MustCompile(`([\w:.-]*style-name)="([^"]*)"`)
		rename := func(s string) string {
			return reStyleRef.ReplaceAllStringFunc(s, func(m string) string {
				parts := reStyleRef.FindStringSubmatch(m)
				if len(parts) < 3 {
					return m
				}
				if sd.origAutoStyleNames[parts[2]] {
					return fmt.Sprintf(`%s="%s%s"`, parts[1], sd.prefix, parts[2])
				}
				return m
			})
		}
		bodyXML = rename(bodyXML)
		// Also rename the style:name definitions themselves.
		autoStylesXML = reStyleNameDef.ReplaceAllStringFunc(autoStylesXML, func(m string) string {
			subs := reStyleNameDef.FindStringSubmatch(m)
			if len(subs) < 2 {
				return m
			}
			name := subs[1]
			if sd.origAutoStyleNames[name] {
				return fmt.Sprintf(`style:name="%s%s"`, sd.prefix, name)
			}
			return m
		})
	}

	// Rename image paths.
	renderedImages := make(map[string][]byte, len(sd.origImages))
	for origPath, data := range sd.origImages {
		fname := strings.TrimPrefix(origPath, "Pictures/")
		newPath := fmt.Sprintf("Pictures/odttpl_sd%d_%s", idx, fname)
		renderedImages[newPath] = data
		bodyXML = strings.ReplaceAll(bodyXML,
			fmt.Sprintf(`"%s"`, origPath),
			fmt.Sprintf(`"%s"`, newPath),
		)
	}

	sd.renderedBodyXML = bodyXML
	sd.renderedImages = renderedImages
	sd.renderedAutoStylesXML = autoStylesXML
}

// getAutoStylesXML returns the (renamed) auto-styles XML fragment.
func (sd *Subdoc) getAutoStylesXML() string {
	return sd.renderedAutoStylesXML
}

// ── fmt.Stringer – called by text/template ────────────────────────────────────

// String implements fmt.Stringer.  text/template calls this when it evaluates
// {{ .subdocVar }}.  The body XML is inserted verbatim into the output.
func (sd *Subdoc) String() string {
	sd.ensureRenamed()
	sd.tpl.registerSubdoc(sd)
	return sd.renderedBodyXML
}
