// Package draw is iskra's renderer: a grid of cells that a program draws whole for each frame, and that writes to the terminal
// only what changed. Package ui is built on it; a program needs it for styles (Style, Color), and to draw a widget of its own.
//
// A Screen is the grid. A Region shows one in place, below a command's output, while the lines before it scroll; a Full shows one on the
// alternate screen. Text is drawn by grapheme clusters with their widths in cells, and text from outside is safe: no control byte of
// it reaches the terminal. A frame allocates nothing.
//
//	r := draw.NewRegion(t) // nil where nothing can be drawn
//	r.Start()
//	defer r.Stop(true)
//	s := r.Begin(1)
//	s.Clear()
//	s.Text(0, 0, "working", draw.Style{Attr: draw.Bold})
//	r.End()
package draw
