// Hand-written tests for org.eclipse.jface.resource (manual.txt): ColorRegistry, FontRegistry,
// JFaceResources' defaults and ImageRegistry.Dispose. org.eclipse.jface.tests has no suite for the
// resource package, so these are not translated. A Display is required: the registries hook its
// disposal and create their colors and fonts on it.

package jfacetests

import (
	"github.com/haiodo/gowt/internal/junit"
	"github.com/haiodo/gowt/jface"
	"github.com/haiodo/gowt/swt"
)

type ResourceRegistryTest struct {
}

func NewResourceRegistryTest() *ResourceRegistryTest {
	return &ResourceRegistryTest{}
}

func (this *ResourceRegistryTest) testColorRegistry() {
	registry := jface.NewColorRegistry()
	wanted := swt.NewRGB(12, 34, 56)
	registry.Put("test.color", wanted)

	color := registry.Get("test.color")
	junit.AssertNotNull(color, "Get returns the color of a key Put")
	junit.AssertEquals(wanted, color.GetRGB(), "the RGB of the color Put")
	junit.AssertSame(color, registry.Get("test.color"), "a second Get returns the cached Color")
	junit.AssertEquals(wanted, registry.GetRGB("test.color"), "GetRGB returns the RGB of the color Put")

	junit.AssertNull(registry.Get("test.color.missing"), "Get of an unknown key")
	junit.AssertNull(registry.GetRGB("test.color.missing"), "GetRGB of an unknown key")
}

func (this *ResourceRegistryTest) testFontRegistry() {
	wanted := swt.DisplayGetCurrent().GetSystemFont().GetFontData()[0]
	registry := jface.NewFontRegistry()
	registry.Put("test.font", []*swt.FontData{wanted})

	data := registry.GetFontData("test.font")
	junit.AssertEquals(1, len(data), "GetFontData returns one FontData for the key Put")
	junit.AssertEquals(wanted, data[0], "GetFontData returns the FontData Put")

	font := registry.Get("test.font")
	junit.AssertNotNull(font, "Get creates the font of a key Put")
	junit.AssertEquals(wanted, font.GetFontData()[0], "the font carries the FontData Put")
}

func (this *ResourceRegistryTest) testFontRegistryUnknownKey() {
	registry := jface.NewFontRegistry()
	defaultData := registry.DefaultFontData()
	junit.AssertTrue(len(defaultData) > 0, "the default font has font data")

	font := registry.Get("test.font.missing")
	junit.AssertNotNull(font, "Get of an unknown key returns the default font")
	junit.AssertEquals(defaultData[0], font.GetFontData()[0], "the font data of the default font")
	junit.AssertEquals(defaultData[0], registry.GetFontData("test.font.missing")[0], "the font data of an unknown key")
}

func (this *ResourceRegistryTest) testJFaceResourcesDialogFont() {
	font := jface.JFaceResourcesGetDialogFont()
	junit.AssertNotNull(font, "the dialog font")
	junit.AssertTrue(len(font.GetFontData()) > 0, "the dialog font has font data")
	junit.AssertNotNull(jface.JFaceResourcesGetDialogFontDescriptor(), "the dialog font descriptor")
}

func (this *ResourceRegistryTest) testJFaceResourcesDefaultImages() {
	image := jface.JFaceResourcesGetImage(jface.DialogDLG_IMG_MESSAGE_ERROR)
	junit.AssertNotNull(image, "the embedded message_error icon")
	junit.AssertTrue(image.GetBounds().Width > 0 && image.GetBounds().Height > 0, "the icon has a size")
}

func (this *ResourceRegistryTest) testJFaceResourcesRegistries() {
	junit.AssertSame(jface.JFaceResourcesGetColorRegistry(), jface.JFaceResourcesGetColorRegistry(), "the color registry")
	junit.AssertSame(jface.JFaceResourcesGetFontRegistry(), jface.JFaceResourcesGetFontRegistry(), "the font registry")
	junit.AssertSame(jface.JFaceResourcesGetImageRegistry(), jface.JFaceResourcesGetImageRegistry(), "the image registry")
}

func (this *ResourceRegistryTest) testInitializeDefaultImagesTwice() {
	registry := jface.JFaceResourcesGetImageRegistry()
	keys := []string{
		jface.WizardDEFAULT_IMAGE,
		jface.DialogDLG_IMG_MESSAGE_INFO,
		jface.DialogDLG_IMG_MESSAGE_WARNING,
		jface.DialogDLG_IMG_MESSAGE_ERROR,
		jface.DialogDLG_IMG_HELP,
		jface.TitleAreaDialogDLG_IMG_TITLE_BANNER,
		jface.PreferenceDialogPREF_DLG_TITLE_IMG,
		jface.PopupDialogPOPUP_IMG_MENU,
		jface.PopupDialogPOPUP_IMG_MENU_DISABLED,
	}
	before := make(map[string]*jface.ImageDescriptor, len(keys))
	for _, key := range keys {
		before[key] = registry.GetDescriptor(key)
		junit.AssertNotNull(before[key], "a default icon descriptor for %s", key)
	}

	junit.AssertDoesNotThrow(jface.JFaceResourcesInitializeDefaultImages, "a second initializeDefaultImages")

	for _, key := range keys {
		junit.AssertSame(before[key], registry.GetDescriptor(key), "the descriptor of %s after a second initializeDefaultImages", key)
	}
}

func (this *ResourceRegistryTest) testImageRegistryDisposeTwice() {
	manager := jface.NewDeviceResourceManager(swt.DisplayGetCurrent())
	registry := jface.NewImageRegistryManager(manager)
	registry.Put("test.image", jface.JFaceResourcesGetImageRegistry().GetDescriptor(jface.DialogDLG_IMG_MESSAGE_ERROR))
	junit.AssertNotNull(registry.Get("test.image"), "the image of the descriptor Put")

	junit.AssertDoesNotThrow(registry.Dispose, "the first Dispose")
	junit.AssertDoesNotThrow(registry.Dispose, "a second Dispose")
}

func init() {
	junit.Register(&junit.Class{
		Name: "ResourceRegistryTest",
		New:  func() any { return NewResourceRegistryTest() },
		Tests: []junit.Test{
			{Name: "testColorRegistry", Run: func(t any) { t.(*ResourceRegistryTest).testColorRegistry() }},
			{Name: "testFontRegistry", Run: func(t any) { t.(*ResourceRegistryTest).testFontRegistry() }},
			{Name: "testFontRegistryUnknownKey", Run: func(t any) { t.(*ResourceRegistryTest).testFontRegistryUnknownKey() }},
			{Name: "testJFaceResourcesDialogFont", Run: func(t any) { t.(*ResourceRegistryTest).testJFaceResourcesDialogFont() }},
			{Name: "testJFaceResourcesDefaultImages", Run: func(t any) { t.(*ResourceRegistryTest).testJFaceResourcesDefaultImages() }},
			{Name: "testJFaceResourcesRegistries", Run: func(t any) { t.(*ResourceRegistryTest).testJFaceResourcesRegistries() }},
			{Name: "testInitializeDefaultImagesTwice", Run: func(t any) { t.(*ResourceRegistryTest).testInitializeDefaultImagesTwice() }},
			{Name: "testImageRegistryDisposeTwice", Run: func(t any) { t.(*ResourceRegistryTest).testImageRegistryDisposeTwice() }},
		},
	})
}
