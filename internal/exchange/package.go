// Package exchange handles bounded native presentation transfers in Go. Only
// PowerPoint and image codec work is delegated to the isolated Python engine.
package exchange

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"strings"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/mediafile"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/zipguard"
	"github.com/future-props-lab/presentation-workshop/internal/document"
)

const MaxBytes = 100 << 20

type File struct {
	Filename string `json:"filename"`
	MIME     string `json:"mime_type"`
	Content  []byte `json:"content"`
}
type Issue struct {
	SlideID   *string `json:"slide_id"`
	ElementID *string `json:"element_id"`
	Code      string  `json:"code"`
	Message   string  `json:"message"`
}
type Parsed struct {
	Title     string          `json:"title"`
	Document  json.RawMessage `json:"document"`
	Assets    map[string]File `json:"assets"`
	Issues    []Issue         `json:"issues"`
	SourceSHA string          `json:"-"`
}

func invalid() error {
	return fault.New(422, "invalid_presentation_file", "文稿文件损坏或结构不受支持")
}
func tooLarge() error {
	return fault.New(413, "import_too_large", "文稿解包后不能超过 100 MiB 或 5000 个文件")
}

// CheckedArchive validates all members before a codec reads any entry. It does
// not extract files or follow archive paths on the host filesystem.
func CheckedArchive(content []byte) (map[string]*zip.File, error) {
	files, err := zipguard.Open(bytes.NewReader(content), int64(len(content)), zipguard.Limits{Entries: 5000, ArchiveBytes: MaxBytes, ExpandedBytes: MaxBytes})
	if err != nil {
		var problem *fault.Error
		if errors.As(err, &problem) && problem.Status == 413 {
			return nil, tooLarge()
		}
		return nil, invalid()
	}
	return files, nil
}
func readEntry(files map[string]*zip.File, name string) ([]byte, error) {
	file := files[name]
	if file == nil || file.FileInfo().IsDir() {
		return nil, invalid()
	}
	var output bytes.Buffer
	if err := zipguard.Copy(context.Background(), file, &output, MaxBytes); err != nil {
		var problem *fault.Error
		if errors.As(err, &problem) && problem.Status == 413 {
			return nil, tooLarge()
		}
		return nil, invalid()
	}
	return output.Bytes(), nil
}
func Native(filename string, content []byte) (Parsed, error) {
	result := Parsed{Assets: map[string]File{}, Issues: []Issue{}}
	if len(content) > MaxBytes {
		return result, tooLarge()
	}
	var raw []byte
	switch strings.ToLower(path.Ext(filename)) {
	case ".json":
		if len(content) > 8<<20 {
			return result, fault.New(413, "import_too_large", "JSON 文稿不能超过 8 MiB")
		}
		raw = content
	case ".fplppt":
		files, err := CheckedArchive(content)
		if err != nil {
			return result, err
		}
		manifest, err := readEntry(files, "manifest.json")
		if err != nil {
			return result, err
		}
		var m struct {
			Format  string `json:"format"`
			Version int    `json:"version"`
			Assets  []struct {
				ID, Path, Filename string
				MIME               string `json:"mime_type"`
			} `json:"assets"`
		}
		if json.Unmarshal(manifest, &m) != nil || m.Format != "fplppt" || m.Version != 1 || len(m.Assets) > 5000 {
			return result, invalid()
		}
		raw, err = readEntry(files, "document.json")
		if err != nil {
			return result, err
		}
		for _, asset := range m.Assets {
			if asset.ID == "" || result.Assets[asset.ID].Filename != "" || !strings.HasPrefix(asset.Path, "assets/") {
				return result, invalid()
			}
			data, err := readEntry(files, asset.Path)
			if err != nil {
				return result, err
			}
			validated, normalized, err := mediafile.Validate(asset.Filename, asset.MIME, data, MaxBytes)
			if err != nil {
				return result, err
			}
			result.Assets[asset.ID] = File{Filename: asset.Filename, MIME: validated.MIME, Content: normalized}
		}
	default:
		return result, fault.New(422, "unsupported_presentation", "请选择 PPTX、JSON 或 .fplppt 文稿")
	}
	var body struct {
		Title    string          `json:"title"`
		Document json.RawMessage `json:"document"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return result, invalid()
	}
	doc, err := document.Normalize(body.Document)
	if err != nil {
		return result, err
	}
	// Reuse the provider-owned transport title contract after upgrading a legacy
	// document; this remains independent of any application database.
	body.Document, err = doc.JSON()
	if err != nil {
		return result, err
	}
	normalized, _ := json.Marshal(body)
	if _, err := document.NormalizeTransport("PresentationProjectIn", normalized); err != nil {
		return result, err
	}
	result.Title, result.Document = body.Title, body.Document
	sum := sha256.Sum256(content)
	result.SourceSHA = hex.EncodeToString(sum[:])
	return result, nil
}

func Package(title string, doc document.Document, assets map[string]File) ([]byte, error) {
	output := &bytes.Buffer{}
	archive := zip.NewWriter(output)
	write := func(name string, raw []byte) error {
		target, err := archive.Create(name)
		if err != nil {
			return err
		}
		_, err = target.Write(raw)
		return err
	}
	raw, err := jsonio.Bytes(map[string]any{"title": title, "document": doc.Value})
	if err != nil {
		return nil, err
	}
	total := len(raw)
	if total > MaxBytes {
		return nil, tooLarge()
	}
	if err := write("document.json", raw); err != nil {
		return nil, err
	}
	entries := []map[string]string{}
	// Stable order gives the same byte-for-byte package for a pinned snapshot.
	ids := sortedKeys(assets)
	for index, id := range ids {
		file := assets[id]
		total += len(file.Content)
		if total > MaxBytes {
			return nil, fault.New(413, "export_too_large", "文稿素材总量不能超过 100 MiB")
		}
		// Archive paths never derive from user-controlled IDs or filenames.
		name := path.Join("assets", indexName(index))
		if err := write(name, file.Content); err != nil {
			return nil, err
		}
		entries = append(entries, map[string]string{"id": id, "path": name, "filename": file.Filename, "mime_type": file.MIME})
	}
	raw, err = jsonio.Bytes(map[string]any{"format": "fplppt", "version": 1, "assets": entries})
	if err != nil {
		return nil, err
	}
	total += len(raw)
	if total > MaxBytes {
		return nil, tooLarge()
	}
	if err := write("manifest.json", raw); err != nil {
		return nil, err
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	if output.Len() > MaxBytes {
		return nil, fault.New(413, "export_too_large", "文稿包不能超过 100 MiB")
	}
	return output.Bytes(), nil
}
