// Run go -C design/icon run . from the repository root after changing nocturne.png.
package main

import (
	"bytes"
	"image"
	"image/png"
	"log"
	"os"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
	"golang.org/x/image/draw"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// Fit the keycap to small Windows icons with about 1% padding on either
// side. Ignore nearly transparent specks outside the illuminated rim.
func taskbarBounds(key image.Image) image.Rectangle {
	b := key.Bounds()
	var ink image.Rectangle
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := key.At(x, y).RGBA(); a >= 0x0808 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	side := max(ink.Dx(), ink.Dy())
	side += 2 * (side / 100)
	origin := ink.Min.Sub(image.Pt((side-ink.Dx())/2, (side-ink.Dy())/2))
	crop := image.Rect(0, 0, side, side).Add(origin)
	if crop.Empty() || !crop.In(b) {
		return b
	}
	return crop
}

func main() {
	source, err := os.ReadFile("nocturne.png")
	check(err)
	key, err := png.Decode(bytes.NewReader(source))
	check(err)
	if key.Bounds().Dx() != key.Bounds().Dy() {
		log.Fatal("expected a square icon")
	}

	render := func(size int, bounds image.Rectangle) image.Image {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(img, img.Bounds(), key, bounds, draw.Src, nil)
		return img
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, render(64, key.Bounds())))
	check(os.WriteFile("../../desktop/assets/devices/app-icon.png", buf.Bytes(), 0644))
	buf.Reset()

	small := taskbarBounds(key)
	var images []image.Image
	for _, size := range []int{16, 20, 24, 28, 32, 36, 40, 48, 60, 64, 72, 80, 96, 128, 256} {
		bounds := key.Bounds()
		if size <= 64 {
			bounds = small
		}
		images = append(images, render(size, bounds))
	}
	icon, err := winres.NewIconFromImages(images)
	check(err)
	check(icon.SaveICO(&buf))
	check(os.WriteFile("GMMK-Lighting.ico", buf.Bytes(), 0644))

	// Wails loads icon group 3 for its native Windows title bar and taskbar.
	var resources winres.ResourceSet
	check(resources.SetIcon(winres.ID(3), icon))
	v, err := os.ReadFile("../../desktop/version.txt")
	check(err)
	var info version.Info
	check(info.Set(0x409, version.ProductName, "Glorious Core Community"))
	check(info.Set(0x409, version.FileDescription, "Glorious Core Community"))
	check(info.Set(0x409, version.OriginalFilename, "GloriousCoreCommunity.exe"))
	info.SetFileVersion(strings.TrimSpace(string(v)))
	info.SetProductVersion(strings.TrimSpace(string(v)))
	resources.SetVersionInfo(info)
	for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64, winres.ArchI386} {
		buf.Reset()
		check(resources.WriteObject(&buf, arch))
		check(os.WriteFile("../../desktop/icon_windows_"+string(arch)+".syso", buf.Bytes(), 0644))
	}
}
