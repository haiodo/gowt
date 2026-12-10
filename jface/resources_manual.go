// Hand-written registration of JFace's font properties: FontRegistry.ReadResourceBundle asks
// jrt.ResourceBundleGetBundle for "org.eclipse.jface.resource.jfacefonts", then appends
// "_<os.name>" and "_<SWT platform>", so the files are embedded at the package root under their
// upstream names and served under the bundle's resource path.

package jface

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/haiodo/gowt/internal/jrt"
)

// The jfacefonts*.properties files are copied verbatim from the org.eclipse.jface bundle's
// resource directory (EPL-2.0). ReadResourceBundle lowercases os.name and the SWT platform name
// and removes their whitespace before appending them, so it selects jfacefonts_macosx (Mac OS X),
// jfacefonts_linux_gtk (Linux on GTK) or jfacefonts_windows10 (Windows 10 on win32); the other
// per-OS and per-version files are there for the platforms whose name matches them, and
// jfacefonts.properties is the fallback for every combination without a file of its own.
//
//go:embed jfacefonts*.properties
var jfaceFonts embed.FS

// jfaceFontsResourceFS serves the flat embed under the bundle's dotted resource name:
// "org.eclipse.jface.resource.jfacefonts_macosx" resolves to jfacefonts_macosx.properties.
type jfaceFontsResourceFS struct{}

const jfaceFontsPrefix = "org.eclipse.jface.resource."

func (jfaceFontsResourceFS) Open(name string) (fs.File, error) {
	if !strings.HasPrefix(name, jfaceFontsPrefix) {
		return nil, fs.ErrNotExist
	}
	return jfaceFonts.Open(strings.TrimPrefix(name, jfaceFontsPrefix))
}

func init() { jrt.RegisterResources(jfaceFontsResourceFS{}) }
