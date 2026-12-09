// Hand-written stand-in for org.eclipse.jface.util.Policy, the only part of it the resource
// registries reach: Policy.logException. The class itself is not translated - its logger is an
// ILogger over IStatus, and the port has no ILogger seam - so j2go maps the static call here.

package jface

import (
	"fmt"
	"os"
)

// PolicyLogException is Policy.logException: the exception goes to the JFace logger, whose default
// implementation (Policy.getDummyLog) writes the status message to stderr. Logging directly to
// stderr keeps that default; there is no setLog seam to install a different logger through.
func PolicyLogException(exception error) {
	fmt.Fprintln(os.Stderr, exception.Error())
}
