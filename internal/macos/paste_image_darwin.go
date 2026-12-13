package macos

import (
	"context"
	"errors"
	"time"

	"github.com/ebitengine/purego/objc"
)

// RawImage reads a native representation without asking AppKit to
// rasterize it. The board must remain alive until the read is complete.
func (p *Pasteboard) RawImage(count int) (data []byte, err error) {
	if p.ChangeCount() != count {
		return nil, errors.New("pasteboard changed")
	}
	withPool(func() {
		for _, mime := range []string{"public.png", "public.tiff"} {
			d := send(p.id, "dataForType:", nsString(mime))
			if d == 0 {
				continue
			}
			if n := objc.Send[int](d, sel("length")); n <= 0 || n > 64<<20 {
				break
			}
			data = goBytes(d)
			break
		}
	})
	if len(data) == 0 || p.ChangeCount() != count {
		return nil, errors.New("pasteboard image unavailable")
	}
	return data, nil
}

// ImageReader captures just the version on the input thread. A late
// provider keeps its own retain until it finishes, even after timeout.
func ImageReader() (func() ([]byte, error), error) {
	board, err := GeneralPasteboard()
	if err != nil {
		return nil, err
	}
	count := board.ChangeCount()
	return func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		type result struct {
			data []byte
			err  error
		}
		value, err := awaitNative(ctx, func(deliver func(result)) {
			go func() {
				defer board.Close()
				data, err := board.RawImage(count)
				deliver(result{data, err})
			}()
		}, func(result) {})
		if err != nil {
			return nil, err
		}
		return value.data, value.err
	}, nil
}
