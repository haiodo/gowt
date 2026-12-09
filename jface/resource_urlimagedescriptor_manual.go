// URLImageDescriptor: an image read from a URL. java.net.URL is not translated, so the location is
// the string form of the jrt.URI that models it, and the image is read from the file path it names
// instead of a stream over the URL's protocol.

package jface

import (
	"net/url"
	"strings"

	"github.com/haiodo/gowt/internal/jrt"
	"github.com/haiodo/gowt/swt"
)

// URLImageDescriptor is org.eclipse.jface.resource.URLImageDescriptor, the descriptor
// ImageDescriptor.createFromURL returns. It reads the named file at its own (100%) zoom; the
// @2x/@1.5x name lookups of the upstream class belong to the HiDPI variant scheme the port leaves
// out (see tooling/j2go/README.md "Round 9 images").
type URLImageDescriptor struct {
	ImageDescriptor
	// url is URL.toExternalForm: the location string the descriptor was created from.
	url string
}

// newURLImageDescriptor is URLImageDescriptor(URL), with super(true): the descriptor is cached.
func newURLImageDescriptor(location any) *URLImageDescriptor {
	this := &URLImageDescriptor{}
	this.impl = this
	this.initImageDescriptorShouldBeCached(true)
	this.url = urlForm(location)
	return this
}

// urlForm is URL.toExternalForm for the two stand-ins the port has: the jrt.URI that models a
// java.net.URL, and a plain path, which is what a Go caller of ImageDescriptorCreateFromURL has to
// pass because internal/jrt is not importable from outside the module.
func urlForm(location any) string {
	switch v := location.(type) {
	case *jrt.URI:
		return v.ToString()
	case string:
		return v
	}
	panic(jrt.NewIllegalArgumentException("image URL is neither a jrt.URI nor a path"))
}

func (this *URLImageDescriptor) getImageData_(zoom int32) *swt.ImageData {
	if zoom != 100 {
		return nil
	}
	path := this.filePath()
	if path == "" {
		return nil
	}
	var data *swt.ImageData
	func() {
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			// getImageData gives no image for an unreadable file (IOException upstream, ERROR_IO
			// from the port's image file open) or undecodable data (ERROR_INVALID_IMAGE).
			if _, ok := r.(*jrt.IOException); ok {
				return
			}
			if e, ok := r.(*swt.SWTException); ok && (e.Code == swt.ERROR_IO || e.Code == swt.ERROR_INVALID_IMAGE) {
				return
			}
			panic(r)
		}()
		data = swt.NewImageDataFilename(path)
	}()
	return data
}

// fileProtocol is FILE_PROTOCOL, with the colon its external form carries.
const fileProtocol = "file:"

// filePath is getFilePath: the file a file: URL names, or a plain path. "" means there is none -
// another protocol would need a stream, and host/relative forms have no path to read.
func (this *URLImageDescriptor) filePath() string {
	path := this.url
	if len(path) >= len(fileProtocol) && strings.EqualFold(path[:len(fileProtocol)], fileProtocol) {
		path = path[len(fileProtocol):]
		// file:/p, file:///p and file://host/p: URL.getPath() drops the authority.
		if strings.HasPrefix(path, "//") {
			path = path[2:]
			i := strings.IndexByte(path, '/')
			if i < 0 {
				return ""
			}
			path = path[i:]
		}
		// The URL's file handler decodes the percent escapes Path.toUri() produces.
		if decoded, err := url.PathUnescape(path); err == nil {
			path = decoded
		}
		return path
	}
	// A "scheme://" prefix is a protocol other than file; a bare colon is not (a Windows drive
	// letter, or a path segment the URL form does not use).
	if i := strings.IndexByte(path, ':'); i > 0 && strings.HasPrefix(path[i+1:], "//") {
		return ""
	}
	return path
}

func (this *URLImageDescriptor) HashCode() int32 { return jrt.StringHashCode(this.url) }

// Equals is equals(Object): another URLImageDescriptor for the same external form.
func (this *URLImageDescriptor) Equals(o any) bool {
	other, ok := o.(*URLImageDescriptor)
	return ok && other.url == this.url
}

// String is toString(), suitable for debugging only.
func (this *URLImageDescriptor) String() string { return "URLImageDescriptor(" + this.url + ")" }
