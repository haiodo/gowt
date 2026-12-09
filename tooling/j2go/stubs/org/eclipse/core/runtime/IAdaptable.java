package org.eclipse.core.runtime;

/**
 * Parser-only stub of org.eclipse.core.runtime.IAdaptable (equinox is not on any source root here). Only the
 * image descriptors the port does not emit implement it.
 */
public interface IAdaptable {
	<T> T getAdapter(Class<T> adapter);
}
