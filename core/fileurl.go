package core

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// FileFromURL returns the file a URL from OnFileDrop, ReadClipboardFiles or a PasteEvent names, for File.Open to read. A file: URL names a local file, which has its path, size and modification time; the web's blob: URL, whose fragment is the file's name, names a file the page holds, which has no path, and has its size, type and time when the page made the URL from a drop. A folder, a file that is not there, a file: URL with a remote host outside Windows, a blob: URL off the web and every other scheme return an error; DirectoryFromURL opens a folder.
func FileFromURL(raw string) (File, error) {
	u, err := parseFileURL(raw)
	if err != nil {
		return File{}, err
	}
	switch u.Scheme {
	case "file":
		return localFileFromURL(u)
	case "blob":
		return blobFileFromURL(u)
	case "":
		return File{}, errors.New("core: relative URLs are not files")
	default:
		return File{}, fmt.Errorf("core: %s URLs are not files", u.Scheme)
	}
}

// DirectoryFromURL returns the folder a file: URL from OnFileDrop, ReadClipboardFiles or a PasteEvent names, read as one from PickDirectories is: it has its name and path, no Token, and is not Writable. A file, a folder that is not there, a file: URL with a remote host outside Windows and every other scheme, the web's blob: URLs included, return an error; FileFromURL opens a file.
func DirectoryFromURL(raw string) (Directory, error) {
	u, err := parseFileURL(raw)
	if err != nil {
		return Directory{}, err
	}
	switch u.Scheme {
	case "file":
	case "":
		return Directory{}, errors.New("core: relative URLs are not folders")
	default:
		return Directory{}, fmt.Errorf("core: %s URLs are not folders", u.Scheme)
	}
	path, err := localPath(u)
	if err != nil {
		return Directory{}, err
	}
	// A folder's URL may end with a slash, which the path of a picked folder does not.
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return Directory{}, fmt.Errorf("core: %w", err)
	}
	if !info.IsDir() {
		return Directory{}, fmt.Errorf("core: %q is not a folder", path)
	}
	return driver.FinishDirectory(Directory{Path: path}, false), nil
}

// parseFileURL parses a URL that FileFromURL or DirectoryFromURL opens.
func parseFileURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, errors.New("core: empty file URL")
	}
	if strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, errors.New("core: file URL has spaces or control characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("core: invalid file URL: %w", err)
	}
	return u, nil
}

// localPath is the path the file: URL u names on this platform.
func localPath(u *url.URL) (string, error) {
	if u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("core: file URL has unsupported components")
	}
	path, err := driver.FileURLPath(u, goruntime.GOOS == "windows")
	if err != nil {
		return "", fmt.Errorf("core: %w", err)
	}
	return path, nil
}

func localFileFromURL(u *url.URL) (File, error) {
	path, err := localPath(u)
	if err != nil {
		return File{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return File{}, fmt.Errorf("core: %w", err)
	}
	if info.IsDir() {
		return File{}, fmt.Errorf("core: %q is a folder", path)
	}
	name := filepath.Base(path)
	return File{Name: name, MIME: driver.MIMEForFile(name), Size: info.Size(), Modified: info.ModTime(), Path: path}, nil
}

func blobFileFromURL(u *url.URL) (File, error) {
	if u.Opaque == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery {
		return File{}, errors.New("core: invalid blob URL")
	}
	name := u.Fragment
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return File{}, errors.New("core: blob URL has no file name")
	}
	if driver.BlobFile == nil {
		return File{}, errors.New("core: blob URLs are files only on the web")
	}
	return driver.BlobFile("blob:"+u.Opaque, name), nil
}
