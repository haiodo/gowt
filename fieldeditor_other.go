//go:build !darwin

package gowt

import "github.com/haiodo/gowt/swt"

func centreField(*swt.Text) {}

func placeFieldEditor(*swt.Text) {}

func unclipField(*swt.Control) {}
