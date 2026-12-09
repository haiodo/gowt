package org.osgi.framework;

/**
 * Parser-only stub of org.osgi.framework.FrameworkUtil (OSGi is not on any source root here); the Go port
 * always takes the non-OSGi branch of the code that calls it.
 */
public final class FrameworkUtil {
	public static Bundle getBundle(Class<?> classFromBundle) {
		return null;
	}
}
