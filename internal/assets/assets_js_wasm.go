package assets

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"syscall/js"
)

func Open(path string) (io.ReadCloser, error) {
	workerURL := js.Global().Get("location").Get("href").String()
	baseURL, err := url.Parse(workerURL)
	if err != nil {
		return nil, fmt.Errorf("resolve asset %q: %w", path, err)
	}

	assetURL := baseURL.ResolveReference(&url.URL{Path: path})
	response, err := http.Get(assetURL.String())
	if err != nil {
		return nil, fmt.Errorf("fetch %q: %w", path, err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("fetch %q: HTTP %d", path, response.StatusCode)
	}
	return response.Body, nil
}
