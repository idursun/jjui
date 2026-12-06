package render

func renderString(dl *DisplayContext, width, height int) string {
	buf := NewScreenBuffer(width, height)
	dl.Render(buf)
	return buf.Render()
}
