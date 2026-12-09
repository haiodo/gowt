package org.eclipse.core.runtime;

/**
 * Parser-only stub of org.eclipse.core.runtime.IPath (equinox is not on any source root here). Only the
 * two members org.eclipse.jface.resource names are modeled; the Go side is jrt.Path where the port uses a
 * path, and ImageDescriptor's class-loader factories are hand-written instead (jface/resource_manual.go).
 */
public interface IPath {
	static IPath fromOSString(String pathString) {
		return null;
	}

	IPath append(String path);

	java.io.File toFile();

	java.nio.file.Path toPath();
}
