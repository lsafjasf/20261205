package demo

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"audit-export/internal/audit"
	"audit-export/internal/mockdata"
)

func versionInfo(rc *audit.ExportReceipt, b *audit.ExportBundle, htmlPage string) VersionInfo {
	return VersionInfo{
		ExportID:          rc.ExportID,
		Version:           rc.Version,
		Mode:              rc.Mode,
		Range:             rc.Range,
		ChainCount:        rc.ChainCount,
		MaskedOccurrences: rc.Masking.MaskedOccurrences,
		CorrelationKeys:   len(rc.Masking.CorrelationKeys),
		BundleSHA256:      rc.BundleSHA256,
		HTMLPage:          htmlPage,
	}
}

// startMockServer boots the local mock on an ephemeral loopback port
// and waits for /healthz. The returned shutdown stops the server.
func startMockServer() (string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{Handler: mockdata.NewMockServer(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(listener) }()
	baseURL := "http://" + listener.Addr().String()
	client := &http.Client{Timeout: time.Second}
	ready := false
	for range 50 {
		resp, getErr := client.Get(baseURL + "/healthz")
		if getErr == nil {
			_ = resp.Body.Close()
			ready = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		_ = listener.Close()
		return "", nil, errors.New("local mock server did not become ready")
	}
	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	return baseURL, shutdown, nil
}
