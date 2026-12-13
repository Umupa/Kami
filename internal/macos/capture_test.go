package macos

import (
	"context"
	"errors"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestOCRRecognitionLanguages(t *testing.T) {
	for _, tt := range []struct {
		my, foreign string
		want        []string
	}{
		{"简体中文", "English", []string{"zh-Hans", "en-US"}},
		{"繁體中文", "日本語", []string{"zh-Hant", "ja-JP"}},
		{" 日本語 ", "韩语", []string{"ja-JP", "ko-KR"}},
		{"한국어", "ko_KR", []string{"ko-KR"}},
		{"中文", "zh_TW", []string{"zh-Hans", "zh-Hant"}},
		{"DE-de", "法语", []string{"de-DE", "fr-FR"}},
		{"unknown", "日文", []string{"ja-JP"}},
		{"unknown", "?", []string{"zh-Hans", "en-US"}},
		{"", "", []string{"zh-Hans", "en-US"}},
	} {
		if got := OCRRecognitionLanguages(tt.my, tt.foreign); !slices.Equal(got, tt.want) {
			t.Errorf("languages for %q, %q = %v, want %v", tt.my, tt.foreign, got, tt.want)
		}
	}
}

func TestSupportedLanguages(t *testing.T) {
	available := []string{"en-US", "zh-Hans", "ja-JP"}
	if got := supportedLanguages([]string{"ko-KR", "ja-JP", "ja-JP", "en-US"}, available); !slices.Equal(got, []string{"ja-JP", "en-US"}) {
		t.Fatalf("unsupported or repeated language: %v", got)
	}
	for _, tags := range [][]string{available, nil} {
		if got := supportedLanguages([]string{"ko-KR"}, tags); !slices.Equal(got, []string{"zh-Hans", "en-US"}) {
			t.Fatalf("fallback: %v", got)
		}
	}
}

// A plain object exercises retain/release without enumerating real displays.
func TestDisplayCache(t *testing.T) {
	if err := openFrameworks(); err != nil {
		t.Fatal(err)
	}
	withPool(func() {
		var cache displayCache
		defer cache.invalidate()
		ctx := context.Background()
		calls := 0
		find := func(context.Context, uint32) (objc.ID, error) {
			calls++
			return send(class("NSObject"), "new"), nil
		}
		get := func(id uint32) objc.ID {
			t.Helper()
			d, err := cache.get(ctx, id, find)
			if err != nil || d == 0 {
				t.Fatalf("display %d: %v", id, err)
			}
			return d
		}
		first := get(1)
		defer send(first, "release")
		hit := get(1)
		send(hit, "release")
		other := get(2)
		send(other, "release")
		if hit != first || calls != 2 {
			t.Fatal("display was not reused by ID")
		}
		cache.invalidate()
		if objc.Send[int](first, sel("retainCount")) != 1 {
			t.Fatal("cache did not balance the display retain")
		}
		fresh := get(1)
		defer send(fresh, "release")
		if fresh == first || calls != 3 {
			t.Fatal("display change did not invalidate cache")
		}

		late, err := cache.get(ctx, 3, func(ctx context.Context, id uint32) (objc.ID, error) {
			cache.invalidate()
			return find(ctx, id)
		})
		if err != nil {
			t.Fatal(err)
		}
		defer send(late, "release")
		if len(cache.byID) != 0 {
			t.Fatal("late enumeration repopulated the cache")
		}
		_, err = cache.get(ctx, 3, func(context.Context, uint32) (objc.ID, error) {
			return 0, context.DeadlineExceeded
		})
		if !errors.Is(err, context.DeadlineExceeded) || len(cache.byID) != 0 {
			t.Fatal("failed enumeration populated the cache")
		}
	})
}

func TestRGBACropWithPremultipliedAlpha(t *testing.T) {
	parent := image.NewRGBA(image.Rect(0, 0, 20, 12))
	src := parent.SubImage(image.Rect(4, 2, 19, 12)).(*image.RGBA)
	for y := range 10 {
		for x := range 15 {
			src.SetRGBA(x+4, y+2, color.RGBA{R: uint8(x), G: uint8(y), B: 63, A: 128})
		}
	}
	img, err := ImageFromRGBA(src)
	if err != nil {
		t.Fatal(err)
	}
	clear(parent.Pix)
	defer img.Release()
	crop, err := img.Crop(Rect{X: 3, Y: 2, W: 7, H: 5})
	if err != nil {
		t.Fatal(err)
	}
	got := crop.RGBA()
	crop.Release()
	if got.Stride != 7*4 || got.Rect != image.Rect(0, 0, 7, 5) {
		t.Fatalf("bitmap layout: %v, stride %d", got.Rect, got.Stride)
	}
	for y := range 5 {
		for x := range 7 {
			if got.RGBAAt(x, y) != (color.RGBA{R: uint8(x + 3), G: uint8(y + 2), B: 63, A: 128}) {
				t.Fatalf("changed pixel at %d,%d", x, y)
			}
		}
	}
}
