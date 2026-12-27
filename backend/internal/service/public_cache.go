package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/wybo/backend/internal/model"
)

const (
	publicBootstrapTTL      = 8 * time.Second
	publicBootstrapMaxItems = 128
)

// PublicBootstrapData aggregates the public storefront's initial payload into one fast response.
type PublicBootstrapData struct {
	Site          map[string]string
	Categories    []model.Category
	Products      []model.Product
	PaidCounts    map[uint]int64
	Announcements []model.Announcement
	Gateways      []PublicGateway
	RecentSales   []RecentSaleItem
}

type cachedBootstrapEntry struct {
	data      *PublicBootstrapData
	expiresAt time.Time
}

type publicSnapshotCache struct {
	mu      sync.RWMutex
	entries map[string]cachedBootstrapEntry
}

func newPublicSnapshotCache() *publicSnapshotCache {
	return &publicSnapshotCache{entries: make(map[string]cachedBootstrapEntry)}
}

func (c *publicSnapshotCache) invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	clear(c.entries)
	c.mu.Unlock()
}

// InvalidatePublicCache clears cached storefront snapshots immediately after catalog/setting mutations.
func (s *Service) InvalidatePublicCache() {
	if s.cache != nil {
		s.cache.invalidate()
	}
}

func (s *Service) bootstrapCacheKey(agentCode string) string {
	var stationID uint
	if s.station != nil {
		stationID = s.station.ID
	}
	return fmt.Sprintf("st:%d|ag:%s", stationID, strings.TrimSpace(agentCode))
}

// PublicBootstrap returns all initial storefront data in one call, backed by a short-TTL
// in-memory cache so concurrent visitors avoid repeating 6-8 database queries per page load.
func (s *Service) PublicBootstrap(agentCode string) (*PublicBootstrapData, error) {
	key := s.bootstrapCacheKey(agentCode)
	now := time.Now()
	if s.cache != nil {
		s.cache.mu.RLock()
		if entry, ok := s.cache.entries[key]; ok && now.Before(entry.expiresAt) {
			s.cache.mu.RUnlock()
			return entry.data, nil
		}
		s.cache.mu.RUnlock()
	}

	site := s.SiteInfo()
	categories, err := s.ListCategories()
	if err != nil {
		return nil, err
	}
	products, _, err := s.ListProducts(0, "", 1, 500)
	if err != nil {
		return nil, err
	}
	if err := s.ApplyPublicAgentPrices(agentCode, products); err != nil {
		return nil, err
	}
	ids := make([]uint, len(products))
	for i, p := range products {
		ids[i] = p.ID
	}
	counts, err := s.PaidOrderCounts(ids...)
	if err != nil {
		return nil, err
	}
	announcements, err := s.ListAnnouncements()
	if err != nil {
		announcements = []model.Announcement{}
	}
	gateways, err := s.CustomerGateways()
	if err != nil {
		gateways = []PublicGateway{}
	}
	sales, err := s.RecentPublicSales(12)
	if err != nil {
		sales = []RecentSaleItem{}
	}

	snap := &PublicBootstrapData{
		Site:          site,
		Categories:    categories,
		Products:      products,
		PaidCounts:    counts,
		Announcements: announcements,
		Gateways:      gateways,
		RecentSales:   sales,
	}

	if s.cache != nil {
		s.cache.mu.Lock()
		if len(s.cache.entries) >= publicBootstrapMaxItems {
			clear(s.cache.entries)
		}
		s.cache.entries[key] = cachedBootstrapEntry{
			data:      snap,
			expiresAt: time.Now().Add(publicBootstrapTTL),
		}
		s.cache.mu.Unlock()
	}
	return snap, nil
}
