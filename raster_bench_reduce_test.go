package toolkit

import "testing"

// The reduced counterparts of the enlarged Image and Wallpaper benchmarks: a
// 2000x1400 source drawn into the 1000x700 window, so every axis is reduced.
// PerPixel runs blitImage's own fallback (the back-end has no DrawImage), the
// primitive runs the back-end's.
func benchImageReduced() Widget { return NewImage(gradient(2000, 1400), 2000, 1400) }
func benchWallpaperReduced() Widget {
	return NewWallpaper(gradient(2000, 1400), 2000, 1400, WallpaperFill)
}

func BenchmarkImageReducedWithPrimitive(b *testing.B) { benchWidget(b, benchImageReduced(), true) }
func BenchmarkImageReducedPerPixel(b *testing.B)      { benchWidget(b, benchImageReduced(), false) }
func BenchmarkWallpaperReducedWithPrimitive(b *testing.B) {
	benchWidget(b, benchWallpaperReduced(), true)
}
func BenchmarkWallpaperReducedPerPixel(b *testing.B) {
	benchWidget(b, benchWallpaperReduced(), false)
}
