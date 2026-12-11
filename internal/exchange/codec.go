package exchange

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/mediafile"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/privatefile"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/process"
	"github.com/future-props-lab/presentation-workshop/internal/document"
)

func sortedKeys[V any](values map[string]V) []string {
	ids := make([]string, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
func indexName(n int) string { return "source-" + strconv.Itoa(n) }

type Codec struct {
	Python, Script, Staging string
	slots                   chan struct{}
}

func NewCodec(python, script, staging string) *Codec {
	return &Codec{Python: python, Script: script, Staging: staging, slots: make(chan struct{}, 2)}
}
func (c *Codec) call(ctx context.Context, body map[string]any) (json.RawMessage, error) {
	if c == nil || !filepath.IsAbs(c.Python) || !filepath.IsAbs(c.Script) {
		return nil, fault.New(503, "codec_unavailable", "文稿专用编解码引擎尚未配置")
	}
	if _, err := privatefile.CheckRoot(c.Staging); err != nil {
		return nil, fault.New(503, "codec_unavailable", "文稿转换临时目录不可用")
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		return nil, fault.New(429, "export_busy", "文稿转换繁忙，请稍后重试")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp(c.Staging, "codec-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	body["schema_version"] = 1
	input, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	if len(input) > 160<<20 {
		return nil, tooLarge()
	}
	result, err := process.Run(ctx, process.Options{Executable: c.Python, Args: []string{"-I", "-B", c.Script}, Dir: root, Input: bytes.NewReader(input), MaxStdout: 160 << 20, Timeout: 2 * time.Minute})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fault.New(503, "codec_failed", "文稿编解码未能完成，请保留原文件")
	}
	var envelope struct {
		Schema int `json:"schema_version"`
		Error  *struct {
			Status int    `json:"status"`
			Code   string `json:"code"`
			Detail string `json:"detail"`
		} `json:"error"`
	}
	if json.Unmarshal(result.Output, &envelope) != nil || envelope.Schema != 1 {
		return nil, fault.New(503, "codec_protocol_invalid", "文稿引擎返回了无效回执")
	}
	if envelope.Error != nil {
		if envelope.Error.Code == "export_too_large" && envelope.Error.Status == 413 {
			return nil, fault.New(413, "export_too_large", "导出矢量兼容图总量过大，请拆分文稿")
		}
		return nil, invalid()
	}
	return result.Output, nil
}
func (c *Codec) Encode(ctx context.Context, doc document.Document, assets map[string]File) ([]byte, error) {
	if doc.Value["template"] != nil {
		return nil, fault.New(422, "unresolved_template", "导出前需要展开模板快照")
	}
	raw, err := c.call(ctx, map[string]any{"operation": "encode", "document": doc.Value, "assets": assets})
	if err != nil {
		return nil, err
	}
	var result struct {
		Content []byte `json:"content"`
	}
	if json.Unmarshal(raw, &result) != nil || len(result.Content) == 0 || len(result.Content) > MaxBytes {
		return nil, invalid()
	}
	files, err := CheckedArchive(result.Content)
	if err != nil {
		return nil, err
	}
	if files["ppt/presentation.xml"] == nil || files["[Content_Types].xml"] == nil {
		return nil, invalid()
	}
	return result.Content, nil
}
func (c *Codec) Decode(ctx context.Context, filename string, content []byte) (Parsed, error) {
	parsed := Parsed{Assets: map[string]File{}, Issues: []Issue{}}
	files, err := CheckedArchive(content)
	if err != nil {
		return parsed, err
	}
	if files["ppt/presentation.xml"] == nil {
		return parsed, invalid()
	}
	title := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	runes := []rune(title)
	if len(runes) > 120 {
		title = string(runes[:120])
	}
	if title == "" {
		title = "导入文稿"
	}
	raw, err := c.call(ctx, map[string]any{"operation": "decode", "title": title, "content": content})
	if err != nil {
		return parsed, err
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return parsed, invalid()
	}
	doc, err := document.Normalize(parsed.Document)
	if err != nil {
		return parsed, err
	}
	parsed.Document, err = doc.JSON()
	if err != nil {
		return parsed, err
	}
	if len(parsed.Assets) > 5000 {
		return parsed, tooLarge()
	}
	total := 0
	for id, file := range parsed.Assets {
		total += len(file.Content)
		if total > MaxBytes {
			return parsed, tooLarge()
		}
		validated, normalized, err := mediafile.Validate(file.Filename, file.MIME, file.Content, MaxBytes)
		if err != nil {
			return parsed, err
		}
		file.MIME, file.Content = validated.MIME, normalized
		parsed.Assets[id] = file
	}
	if parsed.Issues == nil {
		parsed.Issues = []Issue{}
	}
	if parsed.Assets == nil {
		parsed.Assets = map[string]File{}
	}
	sum := sha256.Sum256(content)
	parsed.SourceSHA = hex.EncodeToString(sum[:])
	return parsed, nil
}
