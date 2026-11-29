package mainpage

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"

	"github.com/mattn/go-sixel"
	"golang.org/x/sys/unix"
)

type coverRenderData struct {
	trackId      string
	sixel        string
	cols         int
	rows         int
	cellW        int
	cellH        int
	sixelMaxCols int
	sixelMaxRows int
	topMarker    string
	restMarker   string
	fallback     []string
	img          image.Image
}

func getCellSize() (int, int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err == nil && ws.Col > 0 && ws.Row > 0 && ws.Xpixel > 0 && ws.Ypixel > 0 {
		cw := int(ws.Xpixel) / int(ws.Col)
		ch := int(ws.Ypixel) / int(ws.Row)
		if cw >= 4 && ch >= 8 {
			return cw, ch
		}
	}
	return 10, 22
}

func scaleImageBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	sb := src.Bounds()
	sw := sb.Dx()
	sh := sb.Dy()
	if sw <= 0 || sh <= 0 {
		return dst
	}

	for y := 0; y < dstH; y++ {
		sy := float64(y)*float64(sh-1)/float64(maxInt(1, dstH-1)) + float64(sb.Min.Y)
		y0 := int(sy)
		y1 := minInt(y0+1, sb.Max.Y-1)
		fy := sy - float64(y0)

		for x := 0; x < dstW; x++ {
			sx := float64(x)*float64(sw-1)/float64(maxInt(1, dstW-1)) + float64(sb.Min.X)
			x0 := int(sx)
			x1 := minInt(x0+1, sb.Max.X-1)
			fx := sx - float64(x0)

			c00 := color.RGBAModel.Convert(src.At(x0, y0)).(color.RGBA)
			c10 := color.RGBAModel.Convert(src.At(x1, y0)).(color.RGBA)
			c01 := color.RGBAModel.Convert(src.At(x0, y1)).(color.RGBA)
			c11 := color.RGBAModel.Convert(src.At(x1, y1)).(color.RGBA)

			r := (1-fx)*(1-fy)*float64(c00.R) + fx*(1-fy)*float64(c10.R) + (1-fx)*fy*float64(c01.R) + fx*fy*float64(c11.R)
			g := (1-fx)*(1-fy)*float64(c00.G) + fx*(1-fy)*float64(c10.G) + (1-fx)*fy*float64(c01.G) + fx*fy*float64(c11.G)
			b := (1-fx)*(1-fy)*float64(c00.B) + fx*(1-fy)*float64(c10.B) + (1-fx)*fy*float64(c01.B) + fx*fy*float64(c11.B)

			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(clampByte(r)),
				G: uint8(clampByte(g)),
				B: uint8(clampByte(b)),
				A: 255,
			})
		}
	}
	return dst
}

func clampByte(v float64) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return int(v + 0.5)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func makeCoverMarker(prefix string, width int) string {
	if len(prefix) >= width {
		return prefix[:width]
	}
	return prefix + strings.Repeat("#", width-len(prefix))
}

func buildCoverRenderData(trackId, coverPath string, panelWidth int) *coverRenderData {
	if trackId == "" || coverPath == "" || panelWidth < 14 {
		return nil
	}

	f, err := os.Open(coverPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}

	maxCols := panelWidth - 4
	if maxCols > 32 {
		maxCols = 32
	}
	if maxCols < 10 {
		maxCols = 10
	}
	maxRows := 14

	cols := maxCols
	rows := (cols + 1) / 2
	if rows > maxRows {
		rows = maxRows
		cols = rows * 2
	}

	// Generate 24-bit TrueColor ANSI half-blocks
	ansiImg := scaleImageBilinear(img, cols, rows*2)
	var lines []string
	for y := 0; y < rows*2; y += 2 {
		var sb strings.Builder
		for x := 0; x < cols; x++ {
			top := ansiImg.RGBAAt(x, y)
			bot := ansiImg.RGBAAt(x, y+1)
			sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", top.R, top.G, top.B, bot.R, bot.G, bot.B))
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}

	return &coverRenderData{
		trackId:  trackId,
		cols:     cols,
		rows:     rows,
		fallback: lines,
		img:      img,
	}
}

// RenderANSI generates TrueColor ANSI half-blocks resized to targetCols x maxRows
func (c *coverRenderData) RenderANSI(targetCols, maxRows int) []string {
	if c == nil || c.img == nil || targetCols < 4 || maxRows < 2 {
		if c != nil && len(c.fallback) > 0 {
			return c.fallback
		}
		return nil
	}

	cols := targetCols
	rows := cols / 2
	if rows > maxRows {
		rows = maxRows
		cols = rows * 2
	}
	if cols > targetCols {
		cols = targetCols
		rows = cols / 2
	}
	if rows < 2 {
		rows = 2
		cols = 4
	}

	ansiImg := scaleImageBilinear(c.img, cols, rows*2)
	lines := make([]string, 0, rows)
	for y := 0; y < rows*2; y += 2 {
		var sb strings.Builder
		for x := 0; x < cols; x++ {
			top := ansiImg.RGBAAt(x, y)
			bot := ansiImg.RGBAAt(x, y+1)
			sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", top.R, top.G, top.B, bot.R, bot.G, bot.B))
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}
	return lines
}

// RenderANSICentered returns centered cover block for given box width and max height
func (c *coverRenderData) RenderANSICentered(boxWidth, maxRows int) []string {
	if c == nil {
		return nil
	}
	targetCols := boxWidth
	if targetCols > maxRows*2 {
		targetCols = maxRows * 2
	}
	if targetCols%2 != 0 {
		targetCols--
	}
	lines := c.RenderANSI(targetCols, maxRows)
	if len(lines) == 0 {
		return nil
	}
	actualCols := len(lines) * 2
	pad := (boxWidth - actualCols) / 2
	if pad < 0 {
		pad = 0
	}
	prefix := strings.Repeat(" ", pad)
	res := make([]string, len(lines))
	for i, l := range lines {
		res[i] = prefix + l
	}
	return res
}

func (c *coverRenderData) ANSIBlocks(width int) []string {
	if c == nil {
		return nil
	}
	if c.img != nil {
		maxRows := 14
		return c.RenderANSICentered(width, maxRows)
	}
	if len(c.fallback) == 0 {
		return nil
	}
	pad := (width - c.cols) / 2
	if pad < 0 {
		pad = 0
	}
	prefix := strings.Repeat(" ", pad)
	result := make([]string, len(c.fallback))
	for i, l := range c.fallback {
		result[i] = prefix + l
	}
	return result
}

func (c *coverRenderData) EnsureSixel(maxCols, maxRows int) bool {
	if c == nil || c.img == nil || maxCols < 8 || maxRows < 4 {
		return false
	}

	cw, ch := getCellSize()
	if c.sixel != "" && c.cellW == cw && c.cellH == ch && c.sixelMaxCols == maxCols && c.sixelMaxRows == maxRows {
		return true
	}

	pxW := maxCols * cw
	pxH := maxRows * ch
	sidePx := minInt(pxW, pxH)
	if sidePx < 64 {
		sidePx = 64
	}

	cols := sidePx / cw
	rows := sidePx / ch
	if cols < 4 {
		cols = 4
	}
	if rows < 2 {
		rows = 2
	}
	if cols > maxCols {
		cols = maxCols
	}
	if rows > maxRows {
		rows = maxRows
	}

	// Strictly bound pixel size to <= cols*cw and <= rows*ch so sixel never bleeds past panel borders
	exactPx := minInt(cols*cw, rows*ch)
	if exactPx < 32 {
		exactPx = 32
	}

	scaled := scaleImageBilinear(c.img, exactPx, exactPx)
	var buf bytes.Buffer
	enc := sixel.NewEncoder(&buf)
	enc.Dither = true
	if err := enc.Encode(scaled); err != nil || buf.Len() == 0 {
		return false
	}

	c.sixel = buf.String()
	c.cols = cols
	c.rows = rows
	c.cellW = cw
	c.cellH = ch
	c.sixelMaxCols = maxCols
	c.sixelMaxRows = maxRows
	c.topMarker = makeCoverMarker("@@YM_TOP_", cols)
	c.restMarker = makeCoverMarker("@@YM_ROW_", cols)
	return true
}

func (c *coverRenderData) SixelLines(boxWidth, maxRows int) []string {
	if c == nil {
		return nil
	}
	if c.EnsureSixel(boxWidth, maxRows) && c.sixel != "" {
		pad := (boxWidth - c.cols) / 2
		if pad < 0 {
			pad = 0
		}
		prefix := strings.Repeat(" ", pad)
		lines := make([]string, c.rows)
		lines[0] = prefix + c.topMarker
		for i := 1; i < c.rows; i++ {
			lines[i] = prefix + c.restMarker
		}
		return lines
	}
	return c.RenderANSICentered(boxWidth, maxRows)
}

func (c *coverRenderData) playlistLines(panelWidth int) []string {
	return c.SixelLines(panelWidth, 14)
}

func (c *coverRenderData) injectIntoView(view string) string {
	if c == nil || c.sixel == "" || c.topMarker == "" {
		return view
	}
	// Replace top marker with: save cursor -> draw sixel -> restore cursor -> move right cols
	topRepl := fmt.Sprintf("\x1b[s%s\x1b[u\x1b[%dC", c.sixel, c.cols)
	restRepl := fmt.Sprintf("\x1b[%dC", c.cols)
	view = strings.Replace(view, c.topMarker, topRepl, 1)
	view = strings.ReplaceAll(view, c.restMarker, restRepl)
	return view
}
