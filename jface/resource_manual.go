// Hand-written stand-ins for the org.eclipse.jface.resource seams j2go cannot translate: the
// registries' listener base comes from the org.eclipse.core.commands bundle (modeled by a parser-only
// stub, see tooling/j2go/stubs/org/eclipse/core/commands) and is mapped here through Manual,
// ResourceManager.createImageWithDefault catches exceptions the port has no ILog for, and
// JFaceResources.initializeDefaultImages loads its icons from embedded files instead of an OSGi
// bundle or a class loader.

package jface

import (
	"bytes"
	"embed"
	"fmt"
	"os"

	"github.com/haiodo/gowt/internal/jrt"
	"github.com/haiodo/gowt/swt"
)

// EventManager is org.eclipse.core.commands.common.EventManager, the listener bookkeeping
// ResourceRegistry inherits. It is hand-written rather than translated: the class belongs to the
// org.eclipse.core.commands bundle, so j2go would emit it outside package jface (its Java package
// has no Go home), while every subclass here embeds it by value.
type EventManager struct {
	// A pointer, not jrt.ListenerList itself: EventManager is embedded by value and a lock inside it
	// would make every registry unassignable (go vet copylocks).
	listeners *jrt.ListenerList
}

// NewEventManager is EventManager's no-arg constructor.
func NewEventManager() EventManager {
	return EventManager{listeners: jrt.NewListenerList()}
}

// listenerList is addListenerObject's lazy allocation: a listener list only exists once a listener
// is attached, like Java's null-initialized field.
func (this *EventManager) listenerList() *jrt.ListenerList {
	if this.listeners == nil {
		this.listeners = jrt.NewListenerList()
	}
	return this.listeners
}

// AddListenerObject is addListenerObject: identity compared, so the same listener is added once.
func (this *EventManager) AddListenerObject(listener any) {
	if jrt.IsNil(listener) {
		panic(jrt.NewIllegalArgumentException())
	}
	this.listenerList().Add(listener)
}

func (this *EventManager) RemoveListenerObject(listener any) {
	if jrt.IsNil(listener) {
		panic(jrt.NewIllegalArgumentException())
	}
	if this.listeners != nil {
		this.listeners.Remove(listener)
	}
}

// GetListeners is a copy-on-write snapshot: later adds and removes do not affect it.
func (this *EventManager) GetListeners() []any {
	if this.listeners == nil {
		return nil
	}
	return this.listeners.GetListeners()
}

func (this *EventManager) IsListenerAttached() bool {
	return this.listeners != nil && this.listeners.Size() > 0
}

func (this *EventManager) ClearListeners() {
	if this.listeners != nil {
		this.listeners.Clear()
	}
}

// CreateImageWithDefault is ResourceManager.createImageWithDefault: a descriptor that is nil or
// cannot be realized yields the default image instead of failing the caller.
func (this *ResourceManager) CreateImageWithDefault(descriptorLike ImageDescriptorLike) *swt.Image {
	var descriptor *ImageDescriptor
	if descriptorLike != nil {
		descriptor = descriptorLike.AsImageDescriptor()
	}
	if descriptor == nil {
		return this.GetDefaultImage()
	}
	var image *swt.Image
	var failure error
	func() {
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			// The image could not be loaded: either the resource manager refused the
			// descriptor or SWT failed to decode it.
			switch e := r.(type) {
			case *DeviceResourceException:
				failure = e
			case *swt.SWTException:
				failure = e
			default:
				panic(r)
			}
		}()
		image = this.CreateImage(descriptor)
	}()
	if failure != nil {
		// Policy.getLog().log(Status.warning(...)): the dummy logger Policy installs prints the
		// status message and then its exception to stderr.
		fmt.Fprintln(os.Stderr, fmt.Sprintf("The image could not be loaded: %v", descriptor))
		fmt.Fprintln(os.Stderr, failure)
		return this.GetDefaultImage()
	}
	return image
}

// JFace's default icons are the two slices that upstream's initializeDefaultImages and
// declareImage (manual.txt) make of them, with the OSGi bundle and the class loader replaced by
// go:embed. The files are the PNGs of the same org.eclipse.jface bundle directory the Java code
// falls back to (icons/full/, EPL-2.0 like the translated sources); the SVGs there are not used.
//
//go:embed icons/*.png
var jfaceIcons embed.FS

// jfaceIcon is one declared icon: the registry key and the file's name in icons/ without ".png".
type jfaceIcon struct {
	key  string
	name string
}

// jfaceDefaultIcons is initializeDefaultImages' list, in upstream order.
var jfaceDefaultIcons = []jfaceIcon{
	{WizardDEFAULT_IMAGE, "page"},
	{DialogDLG_IMG_MESSAGE_INFO, "message_info"},
	{DialogDLG_IMG_MESSAGE_WARNING, "message_warning"},
	{DialogDLG_IMG_MESSAGE_ERROR, "message_error"},
	{DialogDLG_IMG_HELP, "help"},
	{TitleAreaDialogDLG_IMG_TITLE_BANNER, "title_banner"},
	{PreferenceDialogPREF_DLG_TITLE_IMG, "pref_dialog_title"},
	{PopupDialogPOPUP_IMG_MENU, "popup_menu"},
	{PopupDialogPOPUP_IMG_MENU_DISABLED, "popup_menu_disabled"},
}

// JFaceResourcesInitializeDefaultImages is JFaceResources.initializeDefaultImages: it declares
// the nine default icons in the JFace image registry that the caller has just created. An icon
// whose file is not embedded is a build error, so it panics with the file name rather than leaving
// a key that silently resolves to no image.
func JFaceResourcesInitializeDefaultImages() {
	for _, icon := range jfaceDefaultIcons {
		if err := declareImage(JFaceResourcesImageRegistry, icon.key, icon.name); err != nil {
			panic(err)
		}
	}
}

// declareImage is JFaceResources.declareImage for an embedded icon: the descriptor returns the
// base PNG's image data at 100% zoom and the @2x file's at 200%. Other zooms get nil, which makes
// SWT fall back to the nearest available data and scale it - what URLImageDescriptor does when the
// bundle ships no @1.5x file. A key that already has a descriptor keeps it, so a repeated
// initialization neither panics in ImageRegistry.Put nor replaces the descriptor.
func declareImage(registry *ImageRegistry, key, name string) error {
	if registry.GetDescriptor(key) != nil {
		return nil
	}
	png, err := jfaceIcons.ReadFile("icons/" + name + ".png")
	if err != nil {
		return fmt.Errorf("jface: embedded icon %s.png: %w", name, err)
	}
	registry.Put(key, ImageDescriptorCreateFromImageDataProvider(&jfaceIconImageDataProvider{
		png:   png,
		png2x: jfaceIcon2x(name),
	}))
	return nil
}

// jfaceIcon2x is the "@2x" variant next to the base file, or nil when there is none: a missing
// high-resolution variant is not an error, SWT scales the 100% data instead.
func jfaceIcon2x(name string) []byte {
	data, err := jfaceIcons.ReadFile("icons/" + name + "@2x.png")
	if err != nil {
		return nil
	}
	return data
}

// jfaceIconImageDataProvider is what an embedded icon's descriptor reads from: the PNG bytes for a
// zoom are decoded when the image is created, not when the descriptor is declared.
type jfaceIconImageDataProvider struct {
	png   []byte
	png2x []byte
}

func (this *jfaceIconImageDataProvider) GetImageData(zoom int32) *swt.ImageData {
	var png []byte
	switch zoom {
	case 100:
		png = this.png
	case 200:
		png = this.png2x
	}
	if png == nil {
		return nil
	}
	return swt.NewImageDataStream(jrt.NewInputStream(bytes.NewReader(png)))
}
