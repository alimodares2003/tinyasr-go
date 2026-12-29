package asr

import (
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Read only the metadata tables at the start of the compressed TZF file.
// TinyASR still validates and loads the full model when a session needs it.
func modelLanguages(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	return readLanguages(io.LimitReader(z, 1<<20))
}

func readLanguages(r io.Reader) ([]string, error) {
	var magic [4]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil {
		return nil, err
	}
	if string(magic[:3]) != "TZF" {
		return nil, fmt.Errorf("invalid model signature %q", magic)
	}
	var codes []string
	// Integer settings precede string settings. Keys and strings have
	// little-endian uint16 lengths. Each table starts with a uint32 count.
	for table := 0; table < 2; table++ {
		var count uint32
		if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
			return nil, err
		}
		for range count {
			key, err := readStringField(r)
			if err != nil {
				return nil, err
			}
			if table == 0 {
				if _, err := io.CopyN(io.Discard, r, 4); err != nil {
					return nil, err
				}
				continue
			}
			value, err := readStringField(r)
			if err != nil {
				return nil, err
			}
			// Skip auxiliary fields such as lang.0.own.
			suffix, found := strings.CutPrefix(key, "lang.")
			if _, err := strconv.ParseUint(suffix, 10, 32); found && err == nil && value != "" {
				codes = append(codes, value)
			}
		}
	}
	if len(codes) == 0 {
		return nil, fmt.Errorf("model contains no language codes")
	}
	return codes, nil
}

func readStringField(r io.Reader) (string, error) {
	var n uint16
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return "", err
	}
	data := make([]byte, n)
	_, err := io.ReadFull(r, data)
	return string(data), err
}

func catalog(dir, path string) (map[string]string, error) {
	var paths []string
	if path != "" {
		file, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		paths = []string{file}
	} else {
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if !file.IsDir() && strings.HasSuffix(file.Name(), ".tzf.gz") {
				paths = append(paths, filepath.Join(dir, file.Name()))
			}
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no .tzf.gz models found in %s", dir)
	}
	languages := make(map[string]string)
	for _, file := range paths {
		codes, err := modelLanguages(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, code := range codes {
			// Follow upstream's English choice and prefer dedicated models
			// such as fa.tzf.gz over older multilingual alternatives.
			name := filepath.Base(file)
			if languages[code] == "" || name == code+".tzf.gz" || (code == "en" && name == "en-ru-uk.tzf.gz") {
				languages[code] = file
			}
		}
	}
	return languages, nil
}
