package service

import (
	"errors"
	"strings"

	"github.com/wybo/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	minCategorySort = -999999
	maxCategorySort = 999999
)

var (
	ErrCategoryName = errors.New("分类名称需要 1–64 字节")
	ErrCategorySort = errors.New("分类权重须为 -999999 到 999999 之间的整数")
)

func categoryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 {
		return "", ErrCategoryName
	}
	return name, nil
}

func validCategorySort(sort int) error {
	if sort < minCategorySort || sort > maxCategorySort {
		return ErrCategorySort
	}
	return nil
}

// CreateCategory 新增分类
func (s *Service) CreateCategory(name string, sort int) (*model.Category, error) {
	name, err := categoryName(name)
	if err != nil {
		return nil, err
	}
	if err := validCategorySort(sort); err != nil {
		return nil, err
	}
	c := &model.Category{Name: name, Sort: sort, Enabled: true}
	if err := s.db.Create(c).Error; err != nil {
		return nil, err
	}
	return c, nil
}

// AdminCategories 分类列表（含停用）
func (s *Service) AdminCategories() ([]model.Category, error) {
	var list []model.Category
	err := s.db.Order("sort asc, id asc").Find(&list).Error
	return list, err
}

func catalogProductIDs(db *gorm.DB) *gorm.DB {
	return db.Model(&model.Product{}).Select("id")
}

// Hold the destination category until the product assignment commits.
func lockProductCategory(tx *gorm.DB, categoryID interface{}) error {
	err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").Where("id = ?", categoryID).Take(&model.Category{}).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("分类不存在")
	}
	return err
}

// CreateProduct 新增商品
func (s *Service) CreateProduct(p *model.Product) error {
	if p.DeliveryMode == "" {
		p.DeliveryMode = model.DeliveryAuto
	}
	if p.DeliveryMode != model.DeliveryAuto && p.DeliveryMode != model.DeliveryManual {
		return errors.New("请选择自动发货或手工发货")
	}
	if !validProductCover(p.Cover) {
		return errors.New("请上传有效的商品图片")
	}
	p.RedeemURL = strings.TrimSpace(p.RedeemURL)
	if p.RedeemURL != "" && (len(p.RedeemURL) > 255 || !validHTTPURL(p.RedeemURL)) {
		return errors.New("兑换地址须为有效的 HTTP(S) 链接，最多 255 字节")
	}
	hint, ok := normalizeRedeemProductHint(p.RedeemProductHint)
	if !ok {
		return errors.New("站内兑换商品类型无效")
	}
	p.RedeemProductHint = hint
	if p.DirectRedeem && p.DeliveryMode == model.DeliveryManual {
		return errors.New("手工发货商品不支持开启站内自动兑换")
	}
	p.Region = strings.TrimSpace(p.Region)
	if len(p.Region) > 32 {
		return errors.New("适用地区名称过长（最多 32 字节）")
	}
	if strings.TrimSpace(p.Name) == "" || len(p.Name) > 128 || p.PriceCents < 0 || p.PriceCents > 10000000000 || p.OriginalPriceCents < 0 || p.OriginalPriceCents > 10000000000 || (p.CostCents != nil && (*p.CostCents < 0 || *p.CostCents > 10000000000)) {
		return errors.New("商品名称、成本或售价不正确")
	}
	enabled := p.Enabled
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockProductCategory(tx, p.CategoryID); err != nil {
			return err
		}
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		if !enabled {
			return tx.Model(p).Update("enabled", false).Error
		}
		return nil
	})
}

// AdminProducts 商品列表（含下架）
func (s *Service) AdminProducts(page, size int) ([]model.Product, int64, error) {
	var list []model.Product
	var total int64
	if err := s.db.Model(&model.Product{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := s.db.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error
	if err == nil {
		for i := range list {
			s.applyPeerAvailability(&list[i])
		}
	}
	return list, total, err
}
