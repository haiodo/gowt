package org.eclipse.core.commands.common;

/**
 * Parser-only stub of org.eclipse.core.commands.common.EventManager (the
 * org.eclipse.core.commands bundle is not on any source root here); Go side: jface/resource_manual.go,
 * mapped in j2go Manual. Java's ListenerList.IDENTITY constructor has no jrt.ListenerList equivalent, so
 * only the five protected methods the resource registries inherit are modeled.
 */
public abstract class EventManager {
	protected final void addListenerObject(Object listener) {}

	protected final void clearListeners() {}

	protected final Object[] getListeners() {
		return new Object[0];
	}

	protected final boolean isListenerAttached() {
		return false;
	}

	protected final void removeListenerObject(Object listener) {}
}
