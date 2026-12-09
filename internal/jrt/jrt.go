// Package jrt hand-writes small Go stand-ins for the java.lang/java.util base types that some
// translated SWT classes extend (SWTException/SWTError extend RuntimeException/Error, TypedEvent
// extends EventObject) but that have no Java source for j2go to translate - see
// tooling/j2go/README.md "Manual superclass embedding". Registered via the same
// Manual.isManual/manual.txt mechanism as Monitor/RoundingMode.
package jrt

import (
	"fmt"
	"os"
	"reflect"
)

// RuntimeException and JavaError carry their own Message/Cause instead of sharing an embedded
// Throwable - see README "Manual superclass embedding" for why, and the ceiling this leaves.
type RuntimeException struct {
	Message string
	Cause   error
}

// NewRuntimeException is new RuntimeException(message) or new RuntimeException(message, cause).
func NewRuntimeException(message string, cause ...error) RuntimeException {
	e := RuntimeException{Message: message}
	if len(cause) > 0 {
		e.Cause = cause[0]
	}
	return e
}

func (e *RuntimeException) Error() string      { return e.Message }
func (e *RuntimeException) GetMessage() string { return e.Message }
func (e *RuntimeException) Unwrap() error      { return e.Cause }
func (e *RuntimeException) PrintStackTrace()   { fmt.Fprintln(os.Stderr, e.Message) }

// Named JavaError, not Error: an embedded field literally named "Error" would shadow its own
// promoted Error() method, so *SWTError would silently stop satisfying Go's error interface.
type JavaError struct {
	Message string
	Cause   error
}

func NewJavaError(message string) JavaError { return JavaError{Message: message} }

func (e *JavaError) Error() string      { return e.Message }
func (e *JavaError) GetMessage() string { return e.Message }
func (e *JavaError) Unwrap() error      { return e.Cause }
func (e *JavaError) PrintStackTrace()   { fmt.Fprintln(os.Stderr, e.Message) }

type IllegalArgumentException struct {
	Message string
	Cause   error
}

// NewIllegalArgumentException covers Java's (), (String), (Throwable) and (String, Throwable).
func NewIllegalArgumentException(args ...any) *IllegalArgumentException {
	e := &IllegalArgumentException{}
	for _, a := range args {
		switch v := a.(type) {
		case string:
			e.Message = v
		case error:
			e.Cause = v
			if e.Message == "" {
				e.Message = v.Error()
			}
		}
	}
	return e
}

func (e *IllegalArgumentException) Error() string      { return e.Message }
func (e *IllegalArgumentException) GetMessage() string { return e.Message }
func (e *IllegalArgumentException) Unwrap() error      { return e.Cause }

// EventObject mirrors java.util.EventObject's one field: the object that fired the event.
type EventObject struct {
	Source any
}

// NewEventObject rejects a null source; a typed nil pointer boxed in the any is null too.
func NewEventObject(source any) EventObject {
	if v := reflect.ValueOf(source); source == nil || v.Kind() == reflect.Pointer && v.IsNil() {
		panic(NewIllegalArgumentException("null source"))
	}
	return EventObject{Source: source}
}

func (e *EventObject) GetSource() any { return e.Source }
