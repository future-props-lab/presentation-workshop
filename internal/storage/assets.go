package storage

import (
	"context"
	"io"
	"slices"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/mediafile"
	"github.com/future-props-lab/presentation-workshop/internal/document"
)

func (s *Store) validateAssets(ctx context.Context, owner string, doc document.Document) ([]string, error) {
	return s.validateStagedAssets(ctx, owner, doc, nil, nil)
}
func (s *Store) validateStagedAssets(ctx context.Context, owner string, doc document.Document, staged map[string]assets.Asset, contents map[string][]byte) ([]string, error) {
	if s.Assets == nil {
		return nil, fault.New(503, "asset_unavailable", "素材库尚未连接")
	}
	references, err := doc.References()
	if err != nil {
		return nil, err
	}
	rows := map[string]assets.Asset{}
	ids := make([]string, 0, len(references))
	for id, kinds := range references {
		asset, found := staged[id]
		if !found {
			var err error
			asset, err = s.Assets.Describe(ctx, owner, id)
			if err != nil {
				return nil, err
			}
		}
		if asset.OwnerID != owner {
			return nil, fault.New(404, "not_found", "素材不属于当前账号")
		}
		if asset.ProjectID.Valid || asset.GalgameProjectID.Valid || asset.VideoProjectID.Valid || asset.MotionProjectID.Valid {
			return nil, fault.New(404, "not_found", "图片不存在或不属于当前账号的公共文件库")
		}
		if len(kinds) != 1 || kinds[0] != asset.Kind {
			return nil, fault.New(422, "invalid_asset_type", "素材类型与引用用途不匹配")
		}
		rows[id] = asset
		ids = append(ids, id)
	}
	slides, _ := doc.Value["slides"].([]any)
	for _, value := range slides {
		slide, _ := value.(map[string]any)
		elements, _ := slide["elements"].([]any)
		for _, value := range elements {
			element, _ := value.(map[string]any)
			id, _ := element["asset_id"].(string)
			if id == "" {
				continue
			}
			asset := rows[id]
			kind, _ := element["kind"].(string)
			if kind != "audio" && kind != "video" && ((kind == "vector" || kind == "formula") != (asset.MIMEType == "image/svg+xml")) {
				return nil, fault.New(422, "invalid_asset_type", "素材类型与图片／矢量元素不匹配")
			}
			if element["vector_color"] != nil {
				if asset.ByteSize > 2<<20 {
					return nil, fault.New(503, "asset_unavailable", "矢量素材超过校验大小限制")
				}
				body, found := contents[id]
				if !found {
					file, _, err := s.Assets.Content(ctx, owner, id)
					if err != nil {
						return nil, err
					}
					body, err = io.ReadAll(io.LimitReader(file, (2<<20)+1))
					file.Close()
					if err != nil {
						return nil, err
					}
				}
				svg, err := mediafile.NormalizeSVG(string(body))
				if err != nil {
					return nil, err
				}
				if !svg.Monochrome {
					return nil, fault.New(422, "invalid_vector_color", "多色 SVG 不支持统一改色")
				}
			}
		}
	}
	slices.Sort(ids)
	return ids, nil
}
