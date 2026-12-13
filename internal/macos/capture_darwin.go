package macos

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Rect is a rectangle in points or pixels, origin top left.
type Rect struct{ X, Y, W, H float64 }

type cgRect struct{ X, Y, W, H float64 }

var (
	cgPreflightScreenCaptureAccess func() bool
	cgRequestScreenCaptureAccess   func() bool
	cgImageGetWidth                func(img uintptr) int
	cgImageGetHeight               func(img uintptr) int
	cgImageRetain                  func(img uintptr) uintptr
	cgImageRelease                 func(img uintptr)
	cgImageCreateWithImageInRect   func(img uintptr, r cgRect) uintptr
	deviceRGB                      uintptr
	cgBitmapContextCreate          func(data unsafe.Pointer, w, h, bits, bytesPerRow int, cs uintptr, info uint32) uintptr
	cgBitmapContextGetData         func(ctx uintptr) unsafe.Pointer
	cgContextDrawImage             func(ctx uintptr, r cgRect, img uintptr)
	cgContextSetBlendMode          func(ctx uintptr, mode int32)
	cgContextRelease               func(ctx uintptr)
	cgBitmapContextCreateImage     func(ctx uintptr) uintptr
	cgContextSetRGBFillColor       func(ctx uintptr, r, g, b, a float64)
	cgContextFillRect              func(ctx uintptr, r cgRect)
	nsBeep                         func()
)

// Bitmap layout of RGBA images: premultiplied alpha last, bytes in order.
const premultipliedLast, byteOrder32Big = 1, 4 << 12
const blendModeCopy = 17 // kCGBlendModeCopy

var loadScreenAccess = sync.OnceValue(func() error {
	if err := openFrameworks(); err != nil {
		return err
	}
	purego.RegisterLibFunc(&cgPreflightScreenCaptureAccess, libCG, "CGPreflightScreenCaptureAccess")
	purego.RegisterLibFunc(&cgRequestScreenCaptureAccess, libCG, "CGRequestScreenCaptureAccess")
	return nil
})

var loadImage = sync.OnceValue(func() error {
	if err := openFrameworks(); err != nil {
		return err
	}
	purego.RegisterLibFunc(&cgImageGetWidth, libCG, "CGImageGetWidth")
	purego.RegisterLibFunc(&cgImageGetHeight, libCG, "CGImageGetHeight")
	purego.RegisterLibFunc(&cgImageRetain, libCG, "CGImageRetain")
	purego.RegisterLibFunc(&cgImageRelease, libCG, "CGImageRelease")
	purego.RegisterLibFunc(&cgImageCreateWithImageInRect, libCG, "CGImageCreateWithImageInRect")
	purego.RegisterLibFunc(&cgBitmapContextCreate, libCG, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cgBitmapContextGetData, libCG, "CGBitmapContextGetData")
	purego.RegisterLibFunc(&cgContextDrawImage, libCG, "CGContextDrawImage")
	purego.RegisterLibFunc(&cgContextSetBlendMode, libCG, "CGContextSetBlendMode")
	purego.RegisterLibFunc(&cgContextRelease, libCG, "CGContextRelease")
	purego.RegisterLibFunc(&cgBitmapContextCreateImage, libCG, "CGBitmapContextCreateImage")
	purego.RegisterLibFunc(&cgContextSetRGBFillColor, libCG, "CGContextSetRGBFillColor")
	purego.RegisterLibFunc(&cgContextFillRect, libCG, "CGContextFillRect")
	purego.RegisterLibFunc(&nsBeep, libAppKit, "NSBeep")
	// All bitmap contexts share one immutable destination color space.
	var createDeviceRGB func() uintptr
	purego.RegisterLibFunc(&createDeviceRGB, libCG, "CGColorSpaceCreateDeviceRGB")
	deviceRGB = createDeviceRGB()
	if deviceRGB == 0 {
		return errors.New("macos: device RGB color space is unavailable")
	}
	return nil
})

func lazyFramework(path string) func() error {
	return sync.OnceValue(func() error {
		_, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		return err
	})
}

var (
	loadScreenCaptureKit = lazyFramework("/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit")
	loadVision           = lazyFramework("/System/Library/Frameworks/Vision.framework/Vision")
)

// ScreenAccess reports whether Screen Recording is granted.
func ScreenAccess() bool { return loadScreenAccess() == nil && cgPreflightScreenCaptureAccess() }

// RequestScreenAccess asks for Screen Recording: macOS prompts the first
// time. It also asks ScreenCaptureKit for the shareable content, which on
// recent macOS is what lists the app in System Settings; the answer is not
// waited for or used.
func RequestScreenAccess() bool {
	if loadScreenAccess() != nil {
		return false
	}
	if cgRequestScreenCaptureAccess() {
		return true
	}
	if loadScreenCaptureKit() != nil {
		return false
	}
	withPool(func() {
		if class("SCShareableContent") == 0 {
			return
		}
		block := objc.NewBlock(func(objc.Block, objc.ID, objc.ID) {})
		defer block.Release()
		send(class("SCShareableContent"), "getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:", false, true, block)
	})
	return false
}

// Image is a captured image. Release it when done.
type Image struct {
	ref  uintptr
	W, H int // pixels
}

// Release frees the image.
func (img *Image) Release() {
	if img != nil && img.ref != 0 {
		cgImageRelease(img.ref)
		img.ref = 0
	}
}

// ErrNoScreenAccess means Screen Recording has not been granted.
var ErrNoScreenAccess = errors.New("macos: Screen Recording is not granted")

// Crop returns the part of img inside r, in pixels.
func (img *Image) Crop(r Rect) (*Image, error) {
	if img == nil || img.ref == 0 || r.W <= 0 || r.H <= 0 {
		return nil, errors.New("macos: crop is empty")
	}
	ref := cgImageCreateWithImageInRect(img.ref, cgRect(r))
	if ref == 0 {
		return nil, errors.New("macos: crop is empty")
	}
	return &Image{ref: ref, W: cgImageGetWidth(ref), H: cgImageGetHeight(ref)}, nil
}

// RGBA draws img into a Go image, for showing it.
func (img *Image) RGBA() *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, img.W, img.H))
	if img.ref == 0 || img.W == 0 || img.H == 0 {
		return out
	}
	ctx := cgBitmapContextCreate(unsafe.Pointer(&out.Pix[0]), img.W, img.H, 8, out.Stride, deviceRGB, premultipliedLast|byteOrder32Big)
	if ctx == 0 {
		return out
	}
	defer cgContextRelease(ctx)
	// Copy into MyGo's final packed buffer. Quartz can blit matching RGBA
	// directly, and still handles row padding, crops and other color profiles.
	cgContextSetBlendMode(ctx, blendModeCopy)
	cgContextDrawImage(ctx, cgRect{W: float64(img.W), H: float64(img.H)}, img.ref)
	return out
}

// Line is a line of text Vision recognized, with its box in the image as
// fractions of its size, origin top left.
type Line struct {
	Text string
	Box  Rect
}

// OCRRecognitionLanguages maps the two free-form settings without loading
// Vision. Availability depends on the request's revision and is checked later.
func OCRRecognitionLanguages(myLanguage, foreignLanguage string) []string {
	var languages []string
	for _, name := range []string{myLanguage, foreignLanguage} {
		var tag string
		switch strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "_", "-") {
		case "中文", "简体中文", "简中", "简体", "中文简体", "中文（简体）", "中文(简体)", "chinese", "simplified chinese", "zh", "zh-cn", "zh-sg", "zh-hans", "zh-hans-cn":
			tag = "zh-Hans"
		case "繁体中文", "繁體中文", "繁中", "繁体", "繁體", "中文繁體", "中文（繁体）", "中文（繁體）", "中文(繁体)", "traditional chinese", "zh-tw", "zh-hk", "zh-mo", "zh-hant", "zh-hant-tw":
			tag = "zh-Hant"
		case "英语", "英文", "英語", "english", "en", "en-us", "en-gb":
			tag = "en-US"
		case "日语", "日文", "日本語", "japanese", "ja", "ja-jp":
			tag = "ja-JP"
		case "韩语", "韩文", "韓語", "한국어", "korean", "ko", "ko-kr":
			tag = "ko-KR"
		case "法语", "法文", "français", "french", "fr", "fr-fr":
			tag = "fr-FR"
		case "德语", "德文", "deutsch", "german", "de", "de-de":
			tag = "de-DE"
		case "西班牙语", "español", "spanish", "es", "es-es":
			tag = "es-ES"
		case "意大利语", "italiano", "italian", "it", "it-it":
			tag = "it-IT"
		case "葡萄牙语", "葡语", "português", "portuguese", "pt", "pt-br":
			tag = "pt-BR"
		case "俄语", "俄文", "русский", "russian", "ru", "ru-ru":
			tag = "ru-RU"
		case "乌克兰语", "українська", "ukrainian", "uk", "uk-ua":
			tag = "uk-UA"
		case "泰语", "ไทย", "thai", "th", "th-th":
			tag = "th-TH"
		case "越南语", "tiếng việt", "vietnamese", "vi", "vi-vn", "vi-vt":
			tag = "vi-VT"
		case "阿拉伯语", "العربية", "arabic", "ar", "ar-sa":
			tag = "ar-SA"
		}
		if tag != "" && !slices.Contains(languages, tag) {
			languages = append(languages, tag)
		}
	}
	if len(languages) == 0 {
		return []string{"zh-Hans", "en-US"}
	}
	return languages
}

// All requests use the default revision at the accurate recognition level.
var accurateLanguages struct {
	once sync.Once
	tags []string
}

func visionLanguages(req objc.ID) []string {
	accurateLanguages.once.Do(func() {
		list := send(req, "supportedRecognitionLanguagesAndReturnError:", 0)
		for i := range objc.Send[int](list, sel("count")) {
			accurateLanguages.tags = append(accurateLanguages.tags, goString(send(list, "objectAtIndex:", i)))
		}
	})
	return accurateLanguages.tags
}

func supportedLanguages(requested, available []string) []string {
	var tags []string
	for _, tag := range requested {
		if slices.Contains(available, tag) && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 {
		for _, tag := range []string{"zh-Hans", "en-US"} {
			if len(available) == 0 || slices.Contains(available, tag) {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

// RecognizeText reads the text in img on this Mac, accurately, in Simplified
// Chinese and English, each line in the language Vision finds for it.
// Lines are ordered by vertical center; capture reconstructs rows and paragraphs.
func RecognizeText(img *Image) ([]Line, error) {
	return RecognizeTextContext(context.Background(), img)
}

// RecognizeTextContext bounds recognition and cancels Vision when the caller
// leaves. The worker owns its image until Vision has actually returned.
func RecognizeTextContext(ctx context.Context, img *Image) ([]Line, error) {
	return RecognizeTextWithLanguages(ctx, img, nil)
}

// RecognizeTextWithLanguages accepts Vision language tags in priority order.
// An empty or unsupported list uses the Chinese and English defaults.
func RecognizeTextWithLanguages(ctx context.Context, img *Image, languages []string) ([]Line, error) {
	if img == nil || img.ref == 0 {
		return nil, errors.New("macos: recognition image is empty")
	}
	if err := loadImage(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	type result struct {
		lines []Line
		err   error
	}
	r, err := awaitNative(ctx, func(deliver func(result)) {
		owned := &Image{ref: cgImageRetain(img.ref), W: img.W, H: img.H}
		langs := slices.Clone(languages)
		go func() {
			defer owned.Release()
			lines, err := recognizeText(ctx, owned, langs)
			deliver(result{lines, err})
		}()
	}, func(result) {})
	if err != nil {
		return nil, fmt.Errorf("macos: text recognition: %w", err)
	}
	return r.lines, r.err
}

func recognizeText(ctx context.Context, img *Image, languages []string) ([]Line, error) {
	if err := loadVision(); err != nil {
		return nil, err
	}
	var lines []Line
	var err error
	withPool(func() {
		req := send(send(send(class("VNRecognizeTextRequest"), "alloc"), "init"), "autorelease")
		if req == 0 {
			err = errors.New("macos: text recognition is unavailable")
			return
		}
		cancelDone := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { send(req, "cancel"); close(cancelDone) })
		defer func() {
			if !stop() {
				<-cancelDone
			}
		}()
		if err = ctx.Err(); err != nil {
			return
		}
		send(req, "setRecognitionLevel:", 0) // accurate
		send(req, "setUsesLanguageCorrection:", true)
		langs := send(class("NSMutableArray"), "array")
		for _, lang := range supportedLanguages(languages, visionLanguages(req)) {
			send(langs, "addObject:", nsString(lang))
		}
		send(req, "setRecognitionLanguages:", langs)
		send(req, "setAutomaticallyDetectsLanguage:", true)

		handler := send(send(send(class("VNImageRequestHandler"), "alloc"), "initWithCGImage:options:", img.ref, send(class("NSDictionary"), "dictionary")), "autorelease")
		reqs := send(class("NSArray"), "arrayWithObject:", req)
		var nserr objc.ID
		if !objc.Send[bool](handler, sel("performRequests:error:"), reqs, unsafe.Pointer(&nserr)) {
			err = fmt.Errorf("macos: text recognition failed: %s", goString(send(nserr, "localizedDescription")))
			return
		}
		results := send(req, "results")
		for i := range objc.Send[int](results, sel("count")) {
			obs := send(results, "objectAtIndex:", i)
			cands := send(obs, "topCandidates:", 1)
			if objc.Send[int](cands, sel("count")) == 0 {
				continue
			}
			text := goString(send(send(cands, "objectAtIndex:", 0), "string"))
			box := objc.Send[cgRect](obs, sel("boundingBox"))
			// Vision's boxes have their origin at the bottom left.
			lines = append(lines, Line{Text: text, Box: Rect{X: box.X, Y: 1 - box.Y - box.H, W: box.W, H: box.H}})
		}
	})
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i].Box, lines[j].Box
		if a.Y+a.H/2 == b.Y+b.H/2 {
			return a.X < b.X
		}
		return a.Y+a.H/2 < b.Y+b.H/2
	})
	return lines, err
}

// ImageFromRGBA copies a Go image into an Image.
func ImageFromRGBA(src *image.RGBA) (*Image, error) {
	if src == nil || src.Rect.Empty() {
		return nil, errors.New("macos: empty image")
	}
	if err := loadImage(); err != nil {
		return nil, err
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	// Quartz owns the backing store so its copy-on-write snapshot never
	// refers to Go memory. A subimage can have padding between rows.
	stride := 4 * w
	ctx := cgBitmapContextCreate(nil, w, h, 8, stride, deviceRGB, premultipliedLast|byteOrder32Big)
	if ctx == 0 {
		return nil, errors.New("macos: bitmap context failed")
	}
	defer cgContextRelease(ctx)
	data := cgBitmapContextGetData(ctx)
	if data == nil {
		return nil, errors.New("macos: bitmap has no pixels")
	}
	dst := &image.RGBA{Pix: unsafe.Slice((*byte)(data), stride*h), Stride: stride, Rect: image.Rect(0, 0, w, h)}
	draw.Draw(dst, dst.Rect, src, src.Rect.Min, draw.Src)
	ref := cgBitmapContextCreateImage(ctx)
	if ref == 0 {
		return nil, errors.New("macos: image creation failed")
	}
	return &Image{ref: ref, W: w, H: h}, nil
}

// WarmUpVision loads both recognizers with actual Chinese and English text.
// Vision unloads them within seconds of idling, so callers warm right before
// the recognition they want to speed up. An image about the size of a framed
// Retina paragraph warms more of the pipeline than a single small line.
func WarmUpVision() {
	WarmUpVisionWithLanguages(nil)
}

// WarmUpVisionWithLanguages warms the same configuration as the next request.
func WarmUpVisionWithLanguages(languages []string) {
	img := warmUpImage()
	if img == nil {
		return
	}
	defer img.Release()
	_, _ = RecognizeTextWithLanguages(context.Background(), img, languages)
}

const warmUpW, warmUpH = 1800, 320

func warmUpImage() *Image {
	ref := warmUpReference()
	if ref == 0 {
		return nil
	}
	return &Image{ref: cgImageRetain(ref), W: warmUpW, H: warmUpH}
}

// Keep just one immutable CGImage for the process. Each worker receives
// its own retain so it can finish or cancel independently.
var warmUpReference = sync.OnceValue(func() uintptr {
	if loadImage() != nil {
		return 0
	}
	var ref uintptr
	withPool(func() {
		rep := send(send(class("NSBitmapImageRep"), "alloc"), "initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:", uintptr(0), warmUpW, warmUpH, 8, 4, true, false, nsString("NSDeviceRGBColorSpace"), 0, 0)
		if rep == 0 {
			return
		}
		defer send(rep, "release")
		graphics := class("NSGraphicsContext")
		send(graphics, "saveGraphicsState")
		defer send(graphics, "restoreGraphicsState")
		send(graphics, "setCurrentContext:", send(graphics, "graphicsContextWithBitmapImageRep:", rep))
		cg := uintptr(send(send(graphics, "currentContext"), "CGContext"))
		if cg == 0 {
			return
		}
		cgContextSetRGBFillColor(cg, 1, 1, 1, 1)
		cgContextFillRect(cg, cgRect{W: warmUpW, H: warmUpH})
		attrs := send(class("NSMutableDictionary"), "dictionary")
		send(attrs, "setObject:forKey:", send(class("NSFont"), "systemFontOfSize:", float64(56)), nsString("NSFont"))
		send(attrs, "setObject:forKey:", send(class("NSColor"), "blackColor"), nsString("NSColor"))
		send(nsString("Kami reads the text you frame"), "drawAtPoint:withAttributes:", struct{ X, Y float64 }{48, 190}, attrs)
		send(nsString("截图翻译，在本机识别中英文"), "drawAtPoint:withAttributes:", struct{ X, Y float64 }{48, 60}, attrs)
		if image := uintptr(send(rep, "CGImage")); image != 0 {
			ref = cgImageRetain(image)
		}
	})
	return ref
})

// CaptureFailureFeedback matches the capture shortcut's nonmodal failure cue.
func CaptureFailureFeedback() {
	if loadImage() == nil {
		nsBeep()
	}
}
