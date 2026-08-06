package openai

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"strings"
	"sync"

	"github.com/abingyyds/Coresubrouter/common"
)

// streamingMultipartBody transforms an already parsed multipart form into a
// new multipart request through an io.Pipe. It deliberately does not build the
// complete upstream body in a bytes.Buffer.
type streamingMultipartBody struct {
	ctx     context.Context
	writeFn func(context.Context, io.Writer) error
	size    int64

	startOnce sync.Once
	mu        sync.Mutex
	reader    *io.PipeReader
	cancel    context.CancelFunc
	closed    bool
}

func newStreamingMultipartBody(ctx context.Context, size int64, writeFn func(context.Context, io.Writer) error) io.ReadCloser {
	if ctx == nil {
		ctx = context.Background()
	}
	return &streamingMultipartBody{ctx: ctx, size: size, writeFn: writeFn}
}

func (b *streamingMultipartBody) ContentLength() int64 {
	if b == nil {
		return 0
	}
	return b.size
}

func (b *streamingMultipartBody) start() {
	b.startOnce.Do(func() {
		reader, writer := io.Pipe()
		writeCtx, cancel := context.WithCancel(b.ctx)

		b.mu.Lock()
		b.reader = reader
		b.cancel = cancel
		closed := b.closed
		b.mu.Unlock()

		if closed {
			cancel()
			_ = reader.Close()
			return
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			err := b.writeFn(writeCtx, writer)
			if err != nil {
				_ = writer.CloseWithError(err)
				return
			}
			_ = writer.Close()
		}()

		// A canceled client request must unblock a writer that is waiting for
		// the transport to consume more bytes.
		go func() {
			select {
			case <-writeCtx.Done():
				_ = reader.CloseWithError(writeCtx.Err())
			case <-done:
			}
		}()
	})
}

func (b *streamingMultipartBody) Read(p []byte) (int, error) {
	b.start()
	b.mu.Lock()
	reader := b.reader
	closed := b.closed
	b.mu.Unlock()
	if closed || reader == nil {
		return 0, io.ErrClosedPipe
	}
	return reader.Read(p)
}

func (b *streamingMultipartBody) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	reader := b.reader
	cancel := b.cancel
	b.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if reader != nil {
		return reader.Close()
	}
	return nil
}

func findImageEditFiles(mf *multipart.Form) (imageFiles []*multipart.FileHeader, maskFile *multipart.FileHeader, err error) {
	if mf == nil || mf.File == nil {
		return nil, nil, fmt.Errorf("no multipart form data found")
	}

	if files := mf.File["image"]; len(files) > 0 {
		imageFiles = files
	} else if files := mf.File["image[]"]; len(files) > 0 {
		imageFiles = files
	} else {
		for fieldName, files := range mf.File {
			if strings.HasPrefix(fieldName, "image[") && len(files) > 0 {
				imageFiles = append(imageFiles, files...)
			}
		}
	}
	if len(imageFiles) == 0 {
		return nil, nil, fmt.Errorf("image is required")
	}

	if files := mf.File["mask"]; len(files) > 0 {
		maskFile = files[0]
	}
	return imageFiles, maskFile, nil
}

func writeImageEditMultipart(ctx context.Context, dst io.Writer, boundary, model string, mf *multipart.Form, imageFiles []*multipart.FileHeader, maskFile *multipart.FileHeader) error {
	writer := multipart.NewWriter(dst)
	if err := writer.SetBoundary(boundary); err != nil {
		return err
	}
	if err := writeMultipartField(ctx, writer, "model", model); err != nil {
		return err
	}

	hasStreamField := false
	if mf != nil {
		for key, values := range mf.Value {
			if key == "model" {
				continue
			}
			if strings.EqualFold(key, "stream") {
				hasStreamField = true
			}
			for _, value := range values {
				if err := writeMultipartField(ctx, writer, key, value); err != nil {
					return err
				}
			}
		}
	}
	if !hasStreamField && !common.IsGPTImage24KModel(model) {
		if err := writeMultipartField(ctx, writer, "stream", "false"); err != nil {
			return err
		}
	}

	for _, fileHeader := range imageFiles {
		if err := writeMultipartFile(ctx, writer, "image", fileHeader); err != nil {
			return err
		}
	}
	if maskFile != nil {
		if err := writeMultipartFile(ctx, writer, "mask", maskFile); err != nil {
			return err
		}
	}
	return writer.Close()
}

type multipartSizeWriter struct {
	size int64
}

func (w *multipartSizeWriter) Write(p []byte) (int, error) {
	w.size += int64(len(p))
	return len(p), nil
}

func imageEditMultipartContentLength(boundary, model string, mf *multipart.Form, imageFiles []*multipart.FileHeader, maskFile *multipart.FileHeader) (int64, error) {
	count := &multipartSizeWriter{}
	writer := multipart.NewWriter(count)
	if err := writer.SetBoundary(boundary); err != nil {
		return 0, err
	}
	if err := writer.WriteField("model", model); err != nil {
		return 0, err
	}

	hasStreamField := false
	if mf != nil {
		for key, values := range mf.Value {
			if key == "model" {
				continue
			}
			if strings.EqualFold(key, "stream") {
				hasStreamField = true
			}
			for _, value := range values {
				if err := writer.WriteField(key, value); err != nil {
					return 0, err
				}
			}
		}
	}
	if !hasStreamField && !common.IsGPTImage24KModel(model) {
		if err := writer.WriteField("stream", "false"); err != nil {
			return 0, err
		}
	}

	for _, fileHeader := range imageFiles {
		if fileHeader == nil {
			return 0, fmt.Errorf("multipart file %q is nil", "image")
		}
		if _, err := writer.CreatePart(imageMultipartFileHeader("image", fileHeader)); err != nil {
			return 0, err
		}
		count.size += fileHeader.Size
	}
	if maskFile != nil {
		if _, err := writer.CreatePart(imageMultipartFileHeader("mask", maskFile)); err != nil {
			return 0, err
		}
		count.size += maskFile.Size
	}
	if err := writer.Close(); err != nil {
		return 0, err
	}
	return count.size, nil
}

func writeMultipartField(ctx context.Context, writer *multipart.Writer, key, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return writer.WriteField(key, value)
}

func writeMultipartFile(ctx context.Context, writer *multipart.Writer, fieldName string, fileHeader *multipart.FileHeader) error {
	if fileHeader == nil {
		return fmt.Errorf("multipart file %q is nil", fieldName)
	}
	file, err := fileHeader.Open()
	if err != nil {
		return fmt.Errorf("failed to open %s file: %w", fieldName, err)
	}
	defer file.Close()

	part, err := writer.CreatePart(imageMultipartFileHeader(fieldName, fileHeader))
	if err != nil {
		return err
	}
	return copyWithContext(ctx, part, file)
}

func imageMultipartFileHeader(fieldName string, fileHeader *multipart.FileHeader) textproto.MIMEHeader {
	mimeType := detectImageMimeType(fileHeader.Filename)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fieldName, fileHeader.Filename))
	header.Set("Content-Type", mimeType)
	return header
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			written := 0
			for written < n {
				if err := ctx.Err(); err != nil {
					return err
				}
				count, writeErr := dst.Write(buf[written:n])
				written += count
				if writeErr != nil {
					return writeErr
				}
				if count == 0 {
					return io.ErrShortWrite
				}
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
