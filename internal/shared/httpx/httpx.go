package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
	"vishbuild/internal/shared/wire"
)

const MaxFile = 16 << 20

const MaxJSON = 24 << 20

type Error struct {
	Status                      int
	Code, Message, SubmissionID string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func Fail(w http.ResponseWriter, err error) {
	var e *Error
	if errors.As(err, &e) {
		JSON(w, e.Status, wire.Error{Code: e.Code, Message: e.Message, SubmissionID: e.SubmissionID})
		return
	}

	if isTimeout(err) {
		JSON(w, 504, wire.Error{Code: "operation_timeout", Message: "Service operation timed out"})
		return
	}

	log.Printf("internal: %v", err)
	JSON(w, 500, wire.Error{Code: "internal_error", Message: "Internal service error"})
}

func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxJSON)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return decodeError(err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return decodeError(err)
	}
	return nil
}

func decodeError(err error) error {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return NewError(413, "request_too_large", "Request body exceeds the allowed size")
	}
	return NewError(400, "invalid_json", "Expected one valid JSON object")
}

const (
	InternalClientTimeout = 8 * time.Second
	GatewayClientTimeout  = 25 * time.Second
	ServerReadTimeout     = 35 * time.Second
	GatewayWriteTimeout   = 8 * time.Minute
)

func Client() *http.Client        { return &http.Client{Timeout: InternalClientTimeout} }
func GatewayClient() *http.Client { return &http.Client{Timeout: GatewayClientTimeout} }

func Do(ctx context.Context, c *http.Client, method, endpoint string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, e := json.Marshal(in)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}

	req, e := http.NewRequestWithContext(ctx, method, endpoint, body)
	if e != nil {
		return e
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, e := c.Do(req)
	if e != nil {
		if isTimeout(e) {
			return NewError(504, "upstream_timeout", "Service request timed out")
		}
		return NewError(503, "upstream_unavailable", "Service request failed")
	}

	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var v wire.Error
		_ = json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&v)
		if v.Code == "" {
			v.Code = "upstream_error"
		}
		if v.Message == "" {
			v.Message = res.Status
		}
		return &Error{
			Status:       res.StatusCode,
			Code:         v.Code,
			Message:      v.Message,
			SubmissionID: v.SubmissionID}
	}

	if out == nil {
		return nil
	}
	if b, ok := out.(*[]byte); ok {
		*b, e = io.ReadAll(io.LimitReader(res.Body, MaxFile+1))
		if e == nil && len(*b) > MaxFile {
			return NewError(502, "oversized_artifact", "Store returned an oversized file")
		}
		return responseReadError(e)
	}
	return responseReadError(json.NewDecoder(io.LimitReader(res.Body, MaxJSON)).Decode(out))
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}

func responseReadError(err error) error {
	if isTimeout(err) {
		return NewError(504, "upstream_timeout", "Service response timed out")
	}
	return err
}

func Serve(addr string, h http.Handler) error {
	return serve(addr, h, 90*time.Second)
}

func ServeGateway(addr string, h http.Handler) error {
	return serve(addr, h, GatewayWriteTimeout)
}

func serve(addr string, h http.Handler, writeTimeout time.Duration) error {
	s := &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       ServerReadTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       60 * time.Second}
	log.Printf("listening on %s", addr)
	return s.ListenAndServe()
}

func Base(s string) string { return strings.TrimRight(s, "/") }

func Wrap(service string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return &Error{
			Status:       e.Status,
			Code:         e.Code,
			Message:      service + ": " + e.Message,
			SubmissionID: e.SubmissionID}
	}
	return fmt.Errorf("%s: %w", service, err)
}
