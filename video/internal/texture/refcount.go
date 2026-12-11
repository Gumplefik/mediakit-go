package texture

import "github.com/Gumplefik/mediakit-go/internal/arc"

// refCount gives a texture context the unexported ARC operations of arc.Ref.
type refCount struct{ ref arc.Ref }

func (r *refCount) init(deinit func()) { r.ref.Init(deinit) }
func (r *refCount) retain()            { r.ref.Retain() }
func (r *refCount) release()           { r.ref.Release() }
func (r *refCount) tryRetain() bool    { return r.ref.TryRetain() }
