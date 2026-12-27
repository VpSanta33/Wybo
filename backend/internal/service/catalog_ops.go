package service

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UpdateProduct 更新商品（仅白名单字段，由 handler 过滤）
func (s *Service) UpdateProduct(id uint, updates map[string]interface{}) error {
	if raw, ok := updates["region"]; ok {
		value, valid := raw.(string)
		value = strings.TrimSpace(value)
		if !valid || len(value) > 32 {
			return errors.New("适用地区名称无效（最多 32 字节）")
		}
		updates["region"] = value
	}
	if raw, ok := updates["delivery_mode"]; ok {
		if raw != model.DeliveryAuto && raw != model.DeliveryManual {
			return errors.New("请选择自动发货或手工发货")
		}
	}
	if raw, ok := updates["cover"]; ok {
		value, valid := raw.(string)
		if !valid {
			return errors.New("请上传有效的商品图片")
		}
		// Existing remote covers remain editable until the merchant replaces them.
		if !validProductCover(value) {
			p, err := s.GetProduct(id)
			if err != nil || p.Cover != value {
				return errors.New("请上传有效的商品图片")
			}
		}
	}
	if raw, ok := updates["redeem_url"]; ok {
		value, valid := raw.(string)
		value = strings.TrimSpace(value)
		if !valid || (value != "" && (len(value) > 255 || !validHTTPURL(value))) {
			return errors.New("兑换地址须为有效的 HTTP(S) 链接，最多 255 字节")
		}
		updates["redeem_url"] = value
	}
	if raw, ok := updates["direct_redeem"]; ok {
		if _, valid := raw.(bool); !valid {
			return errors.New("站内直接兑换开关无效")
		}
	}
	if raw, ok := updates["redeem_product_hint"]; ok {
		value, valid := raw.(string)
		if !valid {
			return errors.New("站内兑换商品类型无效")
		}
		hint, okHint := normalizeRedeemProductHint(value)
		if !okHint {
			return errors.New("站内兑换商品类型无效")
		}
		updates["redeem_product_hint"] = hint
	}
	if raw, ok := updates["billing_cycle_days"]; ok {
		var number float64
		switch v := raw.(type) {
		case float64:
			number = v
		case int64:
			number = float64(v)
		case int:
			number = float64(v)
		default:
			return errors.New("订阅周期天数须为整数")
		}
		if number < -1 || number > 3650 || math.Trunc(number) != number {
			return errors.New("订阅周期天数无效（支持 -1 关闭、0 自动识别或 1–3650 天）")
		}
		updates["billing_cycle_days"] = int(number)
	}
	for _, key := range []string{"price_cents", "cost_cents", "original_price_cents"} {
		if value, ok := updates[key]; ok {
			var number float64
			switch v := value.(type) {
			case float64:
				number = v
			case int64:
				number = float64(v)
			case int:
				number = float64(v)
			default:
				return errors.New("成本与售价必须为非负整数分")
			}
			if number < 0 || number > 10000000000 || math.Trunc(number) != number {
				return errors.New("成本与售价必须为非负整数分")
			}
		}
	}
	if v, ok := updates["name"]; ok {
		n, valid := v.(string)
		if !valid || len(n) == 0 || len(n) > 128 {
			return errors.New("商品名称需要 1–128 字节")
		}
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if v, ok := updates["category_id"]; ok {
			if err := lockProductCategory(tx, v); err != nil {
				return err
			}
		}
		var p model.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&p, id).Error; err != nil {
			return errors.New("商品不存在")
		}
		if mode, ok := updates["delivery_mode"]; ok && p.SupplySource == "upstream" && mode != model.DeliveryAuto {
			return errors.New("请先停用上游映射，再调整为手工发货")
		}
		finalMode := p.DeliveryMode
		if mode, ok := updates["delivery_mode"].(string); ok {
			finalMode = mode
		}
		finalDirect := p.DirectRedeem
		if direct, ok := updates["direct_redeem"].(bool); ok {
			finalDirect = direct
		}
		if finalDirect && finalMode == model.DeliveryManual {
			return errors.New("手工发货商品不支持开启站内自动兑换")
		}
		return tx.Model(&p).Updates(updates).Error
	})
	if err == nil {
		s.InvalidatePublicCache()
	}
	return err
}

type BatchUpdateProductsReq struct {
	IDs        []uint `json:"ids"`
	Action     string `json:"action"`
	Region     string `json:"region"`
	DeltaCents int64  `json:"delta_cents"`
	Sort       *int   `json:"sort"`
}

// BatchUpdateProducts 批量更新商品状态、地区、售价或排序权重
func (s *Service) BatchUpdateProducts(req BatchUpdateProductsReq) (int64, error) {
	seen := make(map[uint]struct{}, len(req.IDs))
	ids := make([]uint, 0, len(req.IDs))
	for _, id := range req.IDs {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return 0, errors.New("请至少选择一件商品")
	}
	if len(ids) > 200 {
		return 0, errors.New("单次最多批量处理 200 件商品")
	}

	var affected int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var products []model.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).Find(&products).Error; err != nil {
			return err
		}
		if len(products) == 0 {
			return errors.New("未找到可更新的商品")
		}
		switch req.Action {
		case "enable", "disable":
			enabled := req.Action == "enable"
			res := tx.Model(&model.Product{}).Where("id IN ?", ids).Update("enabled", enabled)
			if res.Error != nil {
				return res.Error
			}
			affected = res.RowsAffected
			return nil
		case "set_region":
			region := strings.TrimSpace(req.Region)
			if len(region) > 32 {
				return errors.New("适用地区名称无效（最多 32 字节）")
			}
			res := tx.Model(&model.Product{}).Where("id IN ?", ids).Update("region", region)
			if res.Error != nil {
				return res.Error
			}
			affected = res.RowsAffected
			return nil
		case "adjust_price":
			if req.DeltaCents == 0 {
				return errors.New("调价幅度不能为 0")
			}
			if req.DeltaCents < -10000000000 || req.DeltaCents > 10000000000 {
				return errors.New("调价幅度超出允许范围")
			}
			for _, p := range products {
				nextPrice := p.PriceCents + req.DeltaCents
				if nextPrice < 0 {
					return fmt.Errorf("商品「%s」调价后售价低于 0 元，请调整幅度", p.Name)
				}
				if nextPrice > 10000000000 {
					return fmt.Errorf("商品「%s」调价后售价超出上限", p.Name)
				}
				if err := tx.Model(&model.Product{}).Where("id = ?", p.ID).Update("price_cents", nextPrice).Error; err != nil {
					return err
				}
				affected++
			}
			return nil
		case "set_sort":
			if req.Sort == nil || *req.Sort < -999999 || *req.Sort > 999999 {
				return errors.New("排序权重超出有效范围（-999999 至 999999）")
			}
			res := tx.Model(&model.Product{}).Where("id IN ?", ids).Update("sort", *req.Sort)
			if res.Error != nil {
				return res.Error
			}
			affected = res.RowsAffected
			return nil
		default:
			return errors.New("不支持的批量操作类型")
		}
	})
	if err == nil {
		s.InvalidatePublicCache()
	}
	return affected, err
}

// Archive listings before resolving their alerts so stock refreshes see the same row locks.
func archiveProducts(tx *gorm.DB, condition string, id uint) (int64, error) {
	result := tx.Model(&model.Product{}).Where(condition, id).
		Updates(map[string]interface{}{"deleted_at": tx.NowFunc(), "enabled": false})
	if result.Error != nil || result.RowsAffected == 0 {
		return result.RowsAffected, result.Error
	}
	archivedIDs := tx.Unscoped().Model(&model.Product{}).Select("id").
		Where(condition, id).Where("deleted_at IS NOT NULL")
	err := tx.Model(&model.StockAlert{}).Where("status = ? AND product_id IN (?)", "open", archivedIDs).
		Update("status", "resolved").Error
	return result.RowsAffected, err
}

func (s *Service) DeleteProduct(id uint) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		count, err := archiveProducts(tx, "id = ?", id)
		if err != nil {
			return err
		}
		if count == 0 {
			return ErrProductNotFound
		}
		return nil
	})
	if err == nil {
		s.InvalidatePublicCache()
	}
	return err
}

// UpdateCategory 更新分类
func (s *Service) UpdateCategory(id uint, name string, sort *int, enabled *bool) error {
	name, err := categoryName(name)
	if err != nil {
		return err
	}
	fields := map[string]interface{}{"name": name}
	if sort != nil {
		if err := validCategorySort(*sort); err != nil {
			return err
		}
		fields["sort"] = *sort
	}
	if enabled != nil {
		fields["enabled"] = *enabled
	}
	result := s.db.Model(&model.Category{}).Where("id = ?", id).Updates(fields)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// DeleteCategory archives the category and all its listings in the same transaction.
func (s *Service) DeleteCategory(id uint, expectedProducts *int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		// Take the category row lock before archiving members. Assignments hold it FOR SHARE.
		result := tx.Where("id = ?", id).Delete(&model.Category{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("分类不存在，请刷新后重试")
		}
		count, err := archiveProducts(tx, "category_id = ?", id)
		if err != nil {
			return err
		}
		if expectedProducts != nil && count != *expectedProducts {
			return fmt.Errorf("该分类当前有 %d 件商品，请核对数量后重新确认删除", count)
		}
		return nil
	})
}
