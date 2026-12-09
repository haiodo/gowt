package jface

import "github.com/haiodo/gowt/swt"

// Hand-written stand-ins for what layout needs of dialogs.Dialog and what ImageRegistry.Get
// needs of its image keys (the class itself is a later port slice); j2go maps its static calls
// here through Manual. JFaceResources itself is generated in resource_jfaceresources.go.

type Dialog struct{}

// The image registry keys JFaceResources.initializeDefaultImages declares. ImageRegistry.Get
// compares the caller's key against these literals, so the values are copied verbatim from
// upstream, typos included ("dialog_info_imageg", "dialog_messasge_*",
// "popup_menu_image_diabled"). The wizard and dialog classes that declare them are not ported
// yet; the keys are, because the registry is.
const (
	DialogDLG_IMG_ERROR    string = "dialog_error_image"
	DialogDLG_IMG_INFO     string = "dialog_info_imageg"
	DialogDLG_IMG_QUESTION string = "dialog_question_image"
	DialogDLG_IMG_WARNING  string = "dialog_warning_image"

	DialogDLG_IMG_MESSAGE_INFO    string = "dialog_messasge_info_image"
	DialogDLG_IMG_MESSAGE_WARNING string = "dialog_messasge_warning_image"
	DialogDLG_IMG_MESSAGE_ERROR   string = "dialog_message_error_image"
	DialogDLG_IMG_HELP            string = "dialog_help_image"

	TitleAreaDialogDLG_IMG_TITLE_BANNER string = "dialog_title_banner_image"
	PreferenceDialogPREF_DLG_TITLE_IMG  string = "preference_dialog_title_image"
	PopupDialogPOPUP_IMG_MENU           string = "popup_menu_image"
	PopupDialogPOPUP_IMG_MENU_DISABLED  string = "popup_menu_image_diabled"
	WizardDEFAULT_IMAGE                 string = "org.eclipse.jface.wizard.Wizard.pageImage"
)

const (
	horizontalDialogUnitPerChar = 4
	verticalDialogUnitsPerChar  = 8
)

func DialogConvertHeightInCharsToPixels(fm *swt.FontMetrics, chars int32) int32 {
	return fm.GetHeight() * chars
}

func DialogConvertHorizontalDLUsToPixels(fm *swt.FontMetrics, dlus int32) int32 {
	return int32((fm.GetAverageCharacterWidth()*float64(dlus) + horizontalDialogUnitPerChar/2) / horizontalDialogUnitPerChar)
}

func DialogConvertVerticalDLUsToPixels(fm *swt.FontMetrics, dlus int32) int32 {
	return (fm.GetHeight()*dlus + verticalDialogUnitsPerChar/2) / verticalDialogUnitsPerChar
}

func DialogConvertWidthInCharsToPixels(fm *swt.FontMetrics, chars int32) int32 {
	return int32(fm.GetAverageCharacterWidth() * float64(chars))
}
