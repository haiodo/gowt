package org.eclipse.core.runtime;

/**
 * Parser-only stub of org.eclipse.core.runtime.FileLocator (equinox is not on any source root here). It only
 * appears in the bundle-locating JFace code the port does not emit; the Go side resolves files through
 * internal/jrt's resource FS.
 */
public final class FileLocator {
	public static java.net.URL find(org.osgi.framework.Bundle bundle, IPath path) {
		return null;
	}

	public static java.net.URL find(org.osgi.framework.Bundle bundle, IPath path, java.util.Map<String, String> override) {
		return null;
	}

	public static java.net.URL find(java.net.URL url) {
		return null;
	}

	public static java.net.URL toFileURL(java.net.URL url) throws java.io.IOException {
		return null;
	}
}
