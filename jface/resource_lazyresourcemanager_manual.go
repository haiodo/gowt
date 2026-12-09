// LazyResourceManager.LruMap (manual.txt): the access-ordered LinkedHashMap whose
// removeEldestEntry destroys the evicted resource. Hand-written rather than translated: j2go has no
// nested-class emission, and the map is nine lines of eviction on top of a Go map.

package jface

import "github.com/haiodo/gowt/internal/jrt"

// LazyResourceManager_LruMap is LazyResourceManager.LruMap, a LinkedHashMap with access order
// (cacheSize, 0.75f, true) bounded at cacheSize entries: removeEldestEntry destroys the resource
// that was used least recently.
//
// The keys arrive as the embedded *DeviceResourceDescriptor, which has no HashCode/Equals of its
// own (the descriptors that define them do so on the outer type), so jrt.Map compares them by
// identity - the same comparison LazyResourceManager's refCount map makes for the same keys.
type LazyResourceManager_LruMap struct {
	cacheSize int32
	values    *jrt.Map
	// values has no order, so the order of the keys is kept next to it: eldest first, most
	// recently used last.
	order []*DeviceResourceDescriptor
}

func NewLazyResourceManager_LruMap(cacheSize int32) *LazyResourceManager_LruMap {
	return &LazyResourceManager_LruMap{cacheSize: cacheSize, values: jrt.NewMap()}
}

// Remove is LinkedHashMap.remove: the resource manager that cached the descriptor, or nil.
func (this *LazyResourceManager_LruMap) Remove(key *DeviceResourceDescriptor) *ResourceManager {
	cached := jrt.Cast[*ResourceManager](this.values.Remove(key))
	if cached == nil {
		return nil
	}
	this.forget(key)
	return cached
}

// Put is LinkedHashMap.put followed by removeEldestEntry: it returns the resource manager that
// was cached for the descriptor (LazyResourceManager.destroy_ asserts that it is nil), moves a
// replaced key to the most recently used end, and destroys the resource of every entry that the
// put pushes past cacheSize.
func (this *LazyResourceManager_LruMap) Put(key *DeviceResourceDescriptor, value *ResourceManager) *ResourceManager {
	old := jrt.Cast[*ResourceManager](this.values.Put(key, value))
	if old != nil {
		this.forget(key)
	}
	this.order = append(this.order, key)
	for int32(len(this.order)) > this.cacheSize {
		eldest := this.order[0]
		this.order = this.order[1:]
		evicted := jrt.Cast[*ResourceManager](this.values.Remove(eldest))
		evicted.Destroy(eldest)
	}
	return old
}

// forget drops a key's place in the order, keeping the order in step with the map.
func (this *LazyResourceManager_LruMap) forget(key *DeviceResourceDescriptor) {
	for i, k := range this.order {
		if k == key {
			this.order = append(this.order[:i], this.order[i+1:]...)
			return
		}
	}
}
