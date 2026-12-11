package texture

// OwnedContexts returns the pixel-buffer contexts owned by the texture inside
// s, and false if it is neither TextureHW nor TextureSW. Call it where Resize
// and Render run. It is for tests and has no upstream counterpart.
func OwnedContexts(s *SafeResizableTexture) ([]any, bool) {
	var out []any
	switch c := s.child.(type) {
	case *TextureHW:
		for _, x := range c.textureContexts.owned() {
			out = append(out, x)
		}
	case *TextureSW:
		for _, x := range c.textureContexts.owned() {
			out = append(out, x)
		}
	default:
		return nil, false
	}
	return out, true
}
