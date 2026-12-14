package minify

import (
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrAssetNotFound covers all paths the PHP asset controller would refuse,
// including paths outside storage and files with unsupported extensions.
var ErrAssetNotFound = errors.New("minify: asset not found")

// ErrAssetsDisabled is the error returned by PHP's minify() equivalent when
// the application has disabled the route.
var ErrAssetsDisabled = errors.New("minify: asset route is disabled")

// AssetSettings configures the equivalent of PHP's HttpConnectionHandler.
type AssetSettings struct {
	Base, Storage, Prefix                                    string
	MaxBytes                                                 int64
	Minify, InsertSemicolonCSS, InsertSemicolonJS, Obfuscate bool
}

// DefaultAssetSettings serves minified CSS and JS from base/resources at /_minify.
func DefaultAssetSettings(base string) AssetSettings {
	return AssetSettings{Base: base, Storage: "resources", Prefix: "_minify", MaxBytes: 2 * defaultLimit, Minify: true}
}

// Asset is an opened CSS or JS response. Close Body after sending it, including
// for HEAD requests. For example, copy Body to the response with io.Copy.
type Asset struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
}

// ValidAssetPrefix reports whether prefix is a literal, relative route prefix.
func ValidAssetPrefix(prefix string) bool {
	if !assetPath(prefix) {
		return false
	}
	for i := range len(prefix) {
		b := prefix[i]
		if !word(b) && b != '-' && b != '.' && b != '/' {
			return false
		}
	}
	return true
}

func assetPath(file string) bool {
	if file == "" || len(file) > 4096 || strings.ContainsAny(file, "\\:\x00") || strings.HasPrefix(file, "/") {
		return false
	}
	for component := range strings.SplitSeq(file, "/") {
		if component == "" || component == "." || component == ".." {
			return false
		}
	}
	return true
}

func normalizedAsset(file string) (string, bool) {
	if file == "" || len(file) > 4096 || strings.HasPrefix(file, "/") ||
		strings.HasSuffix(file, "/") || strings.ContainsAny(file, "\\:\x00") {
		return "", false
	}
	var segments []string
	for segment := range strings.SplitSeq(file, "/") {
		switch segment {
		case "..":
			return "", false
		case ".", "":
			continue
		default:
			segments = append(segments, segment)
		}
	}
	return strings.Join(segments, "/"), len(segments) > 0
}

func openAsset(settings AssetSettings, file string) (*os.File, os.FileInfo, bool, error) {
	storage := strings.Trim(settings.Storage, "/")
	file, valid := normalizedAsset(file)
	if storage != "." && !assetPath(storage) || !valid {
		return nil, nil, false, ErrAssetNotFound
	}
	base, err := os.OpenRoot(settings.Base)
	if err != nil {
		return nil, nil, false, ErrAssetNotFound
	}
	defer base.Close()
	root, err := base.OpenRoot(filepath.FromSlash(storage))
	if err != nil {
		return nil, nil, false, ErrAssetNotFound
	}
	defer root.Close()
	// Resolve links inside the opened storage root so the extension check
	// uses the actual target name. Keep the final open rooted as well.
	resolved, err := resolveAsset(root, file)
	if err != nil {
		return nil, nil, false, ErrAssetNotFound
	}
	ext := strings.ToLower(path.Ext(resolved))
	if ext != ".js" && ext != ".css" {
		return nil, nil, false, ErrAssetNotFound
	}
	name := filepath.FromSlash(resolved)
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, false, ErrAssetNotFound
	}
	handle, err := root.OpenFile(name, assetOpenFlags, 0)
	if err != nil {
		return nil, nil, false, ErrAssetNotFound
	}
	opened, err := handle.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		handle.Close()
		return nil, nil, false, ErrAssetNotFound
	}
	return handle, opened, ext == ".js", nil
}

func resolveAsset(root *os.Root, file string) (string, error) {
	todo := strings.Split(file, "/")
	var done []string
	links := 0
	for len(todo) > 0 {
		part := todo[0]
		todo = todo[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(done) == 0 {
				return "", ErrAssetNotFound
			}
			done = done[:len(done)-1]
			continue
		}
		name := strings.Join(append(done, part), "/")
		info, err := root.Lstat(filepath.FromSlash(name))
		if err != nil {
			return "", ErrAssetNotFound
		}
		if info.Mode()&os.ModeSymlink == 0 {
			done = append(done, part)
			continue
		}
		links++
		dest, err := root.Readlink(filepath.FromSlash(name))
		if links > 32 || err != nil || filepath.IsAbs(dest) || strings.ContainsAny(dest, "\\:\x00") || len(dest) > 4096 {
			return "", ErrAssetNotFound
		}
		todo = append(strings.Split(dest, "/"), todo...)
	}
	return strings.Join(done, "/"), nil
}

// ServeAsset opens a decoded CSS or JS path beneath storage and optionally
// minifies it. Files above MaxBytes stream from their validated handle.
func ServeAsset(file string, settings AssetSettings) (Asset, error) {
	handle, info, script, err := openAsset(settings, file)
	if err != nil {
		return Asset{}, err
	}
	if script && settings.Obfuscate {
		handle.Close()
		return Asset{}, ErrObfuscation
	}
	contentType := "text/css; charset=UTF-8"
	if script {
		contentType = "application/javascript; charset=UTF-8"
	}
	result := Asset{Body: handle, Size: info.Size(), ContentType: contentType}
	limit := settings.MaxBytes
	if limit <= 0 {
		limit = 2 * defaultLimit
	}
	limit = min(limit, int64(math.MaxInt/outputFactor))
	if !settings.Minify || info.Size() > limit {
		return result, nil
	}
	data, err := io.ReadAll(io.LimitReader(handle, limit+1))
	if err != nil {
		handle.Close()
		return Asset{}, ErrAssetNotFound
	}
	if int64(len(data)) > limit {
		if _, err := handle.Seek(0, io.SeekStart); err != nil {
			handle.Close()
			return Asset{}, ErrAssetNotFound
		}
		if current, err := handle.Stat(); err == nil {
			result.Size = current.Size()
		}
		return result, nil
	}
	handle.Close()
	source := string(data)
	output := source
	if script {
		output = minifyJS(source, settings.InsertSemicolonJS)
	} else {
		output = minifyCSS(source, settings.InsertSemicolonCSS)
	}
	output = bounded(source, output)
	return Asset{Body: io.NopCloser(strings.NewReader(output)), Size: int64(len(output)), ContentType: contentType}, nil
}

// AssetPath implements PHP's minify() helper with the same eligibility checks as
// the asset handler, returning a relative file name for URL generation.
func AssetPath(file string, settings AssetSettings) (string, error) {
	file, ok := normalizedAsset(strings.TrimLeft(file, "/\\"))
	if !ok {
		return "", ErrAssetNotFound
	}
	handle, _, _, err := openAsset(settings, file)
	if err != nil {
		return "", err
	}
	handle.Close()
	return file, nil
}

// AssetURL returns an escaped route path for an eligible asset, without a host.
func AssetURL(file string, settings AssetSettings) (string, error) {
	if !ValidAssetPrefix(settings.Prefix) {
		return "", ErrAssetNotFound
	}
	file, err := AssetPath(file, settings)
	if err != nil {
		return "", err
	}
	segments := strings.Split(file, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return "/" + settings.Prefix + "/" + strings.Join(segments, "/"), nil
}

// AssetHandler is the net/http equivalent of PHP's GET and HEAD asset route.
func AssetHandler(settings AssetSettings) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ValidAssetPrefix(settings.Prefix) {
			http.NotFound(w, r)
			return
		}
		if raw := r.RequestURI; raw != "" {
			if before, _, ok := strings.Cut(raw, "?"); ok {
				raw = before
			}
			if strings.HasSuffix(raw, "/") {
				http.NotFound(w, r)
				return
			}
		}
		file, ok := strings.CutPrefix(r.URL.EscapedPath(), "/"+settings.Prefix+"/")
		if !ok || file == "" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		file, err := url.PathUnescape(strings.TrimLeft(file, "/"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		WriteAsset(w, r, file, settings)
	})
}

// WriteAsset serves a decoded wildcard capture as PHP's asset controller does.
func WriteAsset(w http.ResponseWriter, r *http.Request, file string, settings AssetSettings) {
	asset, err := ServeAsset(file, settings)
	if err != nil {
		if errors.Is(err, ErrObfuscation) {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		} else {
			http.NotFound(w, r)
		}
		return
	}
	defer asset.Body.Close()
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", asset.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(asset.Size, 10))
	w.Header().Set("Cache-Control", "no-cache, private")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.CopyN(w, asset.Body, asset.Size)
	}
}
