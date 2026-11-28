package middleware

import (
	"bufio"
	"compress/gzip"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		writer, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return writer
	},
}

type gzipResponseWriter struct {
	gin.ResponseWriter
	writer *gzip.Writer
	status int
	size   int
}

func (w *gzipResponseWriter) Write(data []byte) (int, error) {
	w.WriteHeaderNow()
	n, err := w.writer.Write(data)
	if n > 0 {
		w.size += n
	}
	return n, err
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	w.WriteHeaderNow()
	n, err := w.writer.Write([]byte(s))
	if n > 0 {
		w.size += n
	}
	return n, err
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if code > 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) WriteHeaderNow() {
	w.Header().Del("Content-Length")
	if w.status > 0 {
		w.ResponseWriter.WriteHeader(w.status)
	}
	w.ResponseWriter.WriteHeaderNow()
}

func (w *gzipResponseWriter) Flush() {
	w.WriteHeaderNow()
	_ = w.writer.Flush()
	w.ResponseWriter.Flush()
}

func (w *gzipResponseWriter) Status() int {
	if w.status > 0 {
		return w.status
	}
	return w.ResponseWriter.Status()
}

func (w *gzipResponseWriter) Size() int {
	if w.size > 0 {
		return w.size
	}
	return w.ResponseWriter.Size()
}

func (w *gzipResponseWriter) Written() bool {
	return w.size > 0 || w.ResponseWriter.Written()
}

func (w *gzipResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hijacker.Hijack()
}

func shouldSkipCompression(c *gin.Context) bool {
	if !strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") {
		return true
	}

	if strings.Contains(strings.ToLower(c.GetHeader("Connection")), "upgrade") {
		return true
	}

	if strings.Contains(strings.ToLower(c.GetHeader("Accept")), "text/event-stream") {
		return true
	}

	requestPath := strings.TrimSpace(c.Request.URL.Path)
	if requestPath == "" {
		return false
	}

	// Skip SSE streaming endpoints and binary downloads.
	if strings.Contains(requestPath, "/api/sse/") || strings.HasSuffix(requestPath, "/api/sse") {
		return true
	}
	if strings.Contains(requestPath, "/downloads/") || strings.Contains(requestPath, "/export") {
		return true
	}

	switch strings.ToLower(path.Ext(requestPath)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".ico", ".woff", ".woff2", ".mp4", ".webm", ".zip", ".gz", ".br", ".pdf", ".sh":
		return true
	default:
		return false
	}
}

// PrecompressedStatic serves build-time precompressed .br / .gz files under
// <basePath>/assets/ directly from disk with zero runtime compression CPU.
func PrecompressedStatic(staticPath, basePath string) gin.HandlerFunc {
	if staticPath == "" {
		return func(c *gin.Context) { c.Next() }
	}
	assetsRoot := filepath.Clean(filepath.Join(staticPath, "assets"))
	assetsPrefix := strings.TrimRight(basePath, "/") + "/assets/"

	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Next()
			return
		}
		reqPath := c.Request.URL.Path
		if !strings.HasPrefix(reqPath, assetsPrefix) {
			c.Next()
			return
		}

		acceptEnc := c.GetHeader("Accept-Encoding")
		var encodings []struct {
			name string
			ext  string
		}
		if strings.Contains(acceptEnc, "br") {
			encodings = append(encodings, struct{ name, ext string }{"br", ".br"})
		}
		if strings.Contains(acceptEnc, "gzip") {
			encodings = append(encodings, struct{ name, ext string }{"gzip", ".gz"})
		}
		if len(encodings) == 0 {
			c.Next()
			return
		}

		rel := path.Clean("/" + strings.TrimPrefix(reqPath, assetsPrefix))
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" || strings.Contains(rel, "..") {
			c.Next()
			return
		}
		fullBase := filepath.Join(assetsRoot, filepath.FromSlash(rel))
		if !strings.HasPrefix(fullBase, assetsRoot+string(filepath.Separator)) {
			c.Next()
			return
		}

		for _, enc := range encodings {
			candidate := fullBase + enc.ext
			info, err := os.Stat(candidate)
			if err != nil || info.IsDir() {
				continue
			}
			if ct := mime.TypeByExtension(filepath.Ext(rel)); ct != "" {
				c.Header("Content-Type", ct)
			}
			c.Header("Content-Encoding", enc.name)
			c.Header("Vary", "Accept-Encoding")
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
			c.File(candidate)
			c.Abort()
			return
		}

		c.Next()
	}
}

// Compression enables gzip compression for compressible responses.
func Compression() gin.HandlerFunc {
	return func(c *gin.Context) {
		if shouldSkipCompression(c) {
			c.Next()
			return
		}

		writer := gzipWriterPool.Get().(*gzip.Writer)
		writer.Reset(c.Writer)
		defer func() {
			_ = writer.Close()
			gzipWriterPool.Put(writer)
		}()

		headers := c.Writer.Header()
		headers.Set("Content-Encoding", "gzip")
		headers.Add("Vary", "Accept-Encoding")
		headers.Del("Content-Length")

		c.Writer = &gzipResponseWriter{
			ResponseWriter: c.Writer,
			writer:         writer,
			status:         c.Writer.Status(),
			size:           0,
		}

		c.Next()
	}
}
