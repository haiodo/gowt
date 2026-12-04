//go:build darwin

// macOS 27 NSComboBoxCell keeps the index selected before removeAllItems and applies it to the items added afterwards:
// after select(4), RemoveAll and five Add, getSelectionIndex returns 4 where SWT expects -1. Deselecting before
// removeAllItems clears it; deselectItemAtIndex after it does not. Skipped in tooling/j2go/manual.txt, so the generated
// twin is gone.
package cocoa

func (this *NSComboBox) RemoveAllItems() {
	if index := this.IndexOfSelectedItem(); index != -1 {
		this.DeselectItemAtIndex(index)
	}
	OSObjc_msgSend(this.Id, OSSel_removeAllItems)
}
