package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jesenko/jemogfix-mcp/internal/jemogfix"
	"github.com/jesenko/jemogfix-mcp/internal/parser"
)

func (s *Service) rawStockForProduct(ctx context.Context, group, item string, stores []int) ([]jemogfix.RawStock, error) {
	nums := uniqueSortedInts(stores)
	if len(nums) == 0 {
		return nil, errors.New("no stores given for stock lookup")
	}
	key := fmt.Sprintf("stock:%s:%s:%s", group, item, intsKey(nums))
	return cachedValue(s, key, s.cfg.StockTTL, func() ([]jemogfix.RawStock, error) {
		return s.client.GetStockForProduct(ctx, group, item, nums)
	})
}

func (s *Service) storeStockLines(ctx context.Context, group, item string, stores []int) ([]jemogfix.StockLine, error) {
	raw, err := s.rawStockForProduct(ctx, group, item, stores)
	if err != nil {
		return nil, err
	}
	lines := make([]jemogfix.StockLine, 0, len(raw))
	for _, r := range raw {
		lines = append(lines, r.ToStockLine())
	}
	return lines, nil
}

func (s *Service) productMeta(ctx context.Context, erp string) (*jemogfix.RawProduct, error) {
	return cachedValue(s, "product:"+erp, s.cfg.ProductTTL, func() (*jemogfix.RawProduct, error) {
		return s.client.SearchProduct(ctx, erp)
	})
}

// CheckStock checks live stock and shelf location for one or more items at a
// store, near a postal code/city, or around coordinates.
func (s *Service) CheckStock(ctx context.Context, p CheckStockParams) (CheckStockOutput, error) {
	if len(p.Items) == 0 {
		return CheckStockOutput{}, errors.New("items is required (at least one item with erp_item_no)")
	}
	nearMode := strings.TrimSpace(p.Near) != "" || (p.Latitude != nil && p.Longitude != nil)

	maxStores := p.MaxStores
	if maxStores <= 0 {
		if nearMode {
			maxStores = 3
		} else {
			maxStores = 1
		}
	}
	if maxStores > 10 {
		maxStores = 10
	}

	var storeNumbers []int
	storeDist := map[int]float64{}

	if nearMode {
		lat, lng, err := s.resolveNearPoint(ctx, p.Near, p.Latitude, p.Longitude)
		if err != nil {
			return CheckStockOutput{}, err
		}
		cands, err := s.nearestDirectoryStores(ctx, lat, lng, p.RadiusKm, maxStores)
		if err != nil {
			return CheckStockOutput{}, err
		}
		for _, c := range cands {
			num, err := s.resolveStoreNumber(ctx, c.store.Slug)
			if err != nil {
				continue
			}
			if containsInt(storeNumbers, num) {
				continue
			}
			storeNumbers = append(storeNumbers, num)
			storeDist[num] = c.dist
		}
		if len(storeNumbers) == 0 {
			return CheckStockOutput{}, fmt.Errorf("no stores found near %q", p.Near)
		}
	} else {
		one := effectiveStore(p.StoreNumber, s.cfg.DefaultStore)
		if one <= 0 {
			return CheckStockOutput{}, errors.New("provide store (store number / aspect4Number), or near (postal code or city), or set JEMOGFIX_DEFAULT_STORE")
		}
		storeNumbers = []int{one}
	}

	infos, _ := s.storeInfosByNumber(ctx, storeNumbers)
	storeRefs := make([]StoreRef, 0, len(storeNumbers))
	storeCoords := map[int][2]float64{}
	for _, num := range storeNumbers {
		ref := StoreRef{StoreNumber: num}
		if info, ok := infos[num]; ok {
			ref.Name = info.Title
			ref.Address = info.Address
			ref.ZipCode = info.ZipCode
			ref.City = info.City
			storeCoords[num] = [2]float64{info.Position.Latitude, info.Position.Longitude}
		}
		storeRefs = append(storeRefs, ref)
	}

	results := make([]StockItemResult, 0, len(p.Items))
	for _, item := range p.Items {
		erp := strings.TrimSpace(item.ERPItemNo)
		if erp == "" {
			return CheckStockOutput{}, errors.New("each item requires erp_item_no")
		}
		group := strings.TrimSpace(item.ERPGroupNo)
		title, productURL := "", ""

		if prod, err := s.productMeta(ctx, erp); err == nil {
			if group == "" {
				group = prod.ERPGroupNo
			}
			title = prod.Title
			if prod.URL != "" {
				productURL = s.client.BaseURL() + prod.URL
			}
		} else if group == "" {
			return CheckStockOutput{}, fmt.Errorf("could not resolve erp_group_no for item %s: %w", erp, err)
		}

		raw, err := s.rawStockForProduct(ctx, group, erp, storeNumbers)
		if err != nil {
			return CheckStockOutput{}, fmt.Errorf("stock lookup failed for item %s: %w", erp, err)
		}
		byStore := map[int]jemogfix.RawStock{}
		for _, r := range raw {
			if r.Type == 40 {
				byStore[r.StoreNumber] = r
			}
		}

		itemRes := StockItemResult{
			ERPItemNo:  erp,
			ERPGroupNo: group,
			Title:      title,
			URL:        productURL,
			Quantity:   item.Quantity,
		}
		for _, num := range storeNumbers {
			var dist *float64
			if d, ok := storeDist[num]; ok {
				dd := d
				dist = &dd
			}
			rs := stockResultForStore(num, byStore[num], storeNameFromInfos(infos, num), dist)
			itemRes.Results = append(itemRes.Results, rs)
		}
		itemRes.Sufficient = resultsSatisfy(itemRes.Results, item.Quantity)

		if p.IncludeAlternatives && !itemRes.Sufficient && !nearMode && len(storeNumbers) == 1 {
			current := storeNumbers[0]
			if coords, ok := storeCoords[current]; ok {
				alts, err := s.alternativeStores(ctx, group, erp, current, coords, item.Quantity)
				if err == nil {
					itemRes.Alternatives = alts
				}
			}
		}
		results = append(results, itemRes)
	}

	return CheckStockOutput{
		Stores:     storeRefs,
		Items:      results,
		ObservedAt: s.observedAt(),
	}, nil
}

func (s *Service) alternativeStores(ctx context.Context, group, item string, currentStore int, coords [2]float64, quantity int) ([]StoreStockResult, error) {
	cands, err := s.nearestDirectoryStores(ctx, coords[0], coords[1], nil, 6)
	if err != nil {
		return nil, err
	}
	// Exclude the current store by matching coordinates (directory may not
	// carry the store number without an extra request per store).
	filtered := make([]nearStoreCandidate, 0, len(cands))
	for _, c := range cands {
		if math.Abs(c.store.Latitude-coords[0]) < 1e-6 && math.Abs(c.store.Longitude-coords[1]) < 1e-6 {
			continue
		}
		filtered = append(filtered, c)
		if len(filtered) >= 4 {
			break
		}
	}

	var altNums []int
	altDist := map[int]float64{}
	for _, c := range filtered {
		num, err := s.resolveStoreNumber(ctx, c.store.Slug)
		if err != nil || num == currentStore || containsInt(altNums, num) {
			continue
		}
		altNums = append(altNums, num)
		altDist[num] = c.dist
	}
	if len(altNums) == 0 {
		return nil, nil
	}

	allStores := append([]int{currentStore}, altNums...)
	raw, err := s.rawStockForProduct(ctx, group, item, allStores)
	if err != nil {
		return nil, err
	}
	altRaw := map[int]jemogfix.RawStock{}
	for _, r := range raw {
		if r.Type == 40 {
			altRaw[r.StoreNumber] = r
		}
	}
	altInfos, _ := s.storeInfosByNumber(ctx, altNums)

	out := make([]StoreStockResult, 0, len(altNums))
	for _, num := range altNums {
		r, ok := altRaw[num]
		if !ok || r.Amount <= 0 {
			continue
		}
		if quantity > 0 && r.Amount < quantity {
			continue
		}
		d := altDist[num]
		rs := stockResultForStore(num, r, storeNameFromInfos(altInfos, num), &d)
		if rs.InStock {
			out = append(out, rs)
		}
	}
	return out, nil
}

type nearStoreCandidate struct {
	store parser.DirectoryStore
	dist  float64
}

func (s *Service) nearestDirectoryStores(ctx context.Context, lat, lng float64, radiusKm *float64, limit int) ([]nearStoreCandidate, error) {
	dir, err := s.storeDirectory(ctx)
	if err != nil {
		return nil, err
	}
	cands := make([]nearStoreCandidate, 0, len(dir))
	for _, st := range dir {
		d := haversineKm(lat, lng, st.Latitude, st.Longitude)
		if radiusKm != nil && d > *radiusKm {
			continue
		}
		cands = append(cands, nearStoreCandidate{store: st, dist: d})
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].dist < cands[j].dist })
	if limit > 0 && len(cands) > limit {
		cands = cands[:limit]
	}
	return cands, nil
}

func (s *Service) resolveNearPoint(ctx context.Context, near string, lat, lng *float64) (float64, float64, error) {
	if lat != nil && lng != nil {
		return *lat, *lng, nil
	}
	dir, err := s.storeDirectory(ctx)
	if err != nil {
		return 0, 0, err
	}
	tokens := queryTokens(near)
	if len(tokens) == 0 {
		return 0, 0, errors.New("near must be a postal code or city name")
	}
	bestScore := 0
	var best []parser.DirectoryStore
	for _, st := range dir {
		score := storeMatchScore(st, tokens)
		if score == 0 {
			continue
		}
		if score > bestScore {
			bestScore = score
			best = best[:0]
			best = append(best, st)
		} else if score == bestScore {
			best = append(best, st)
		}
	}
	if len(best) == 0 {
		return 0, 0, fmt.Errorf("could not find a store near %q", near)
	}
	var sumLat, sumLng float64
	for _, st := range best {
		sumLat += st.Latitude
		sumLng += st.Longitude
	}
	n := float64(len(best))
	return sumLat / n, sumLng / n, nil
}

func stockResultForStore(storeNumber int, raw jemogfix.RawStock, storeName string, dist *float64) StoreStockResult {
	line := raw.ToStockLine()
	return StoreStockResult{
		StoreNumber:    storeNumber,
		StoreName:      storeName,
		DistanceKm:     dist,
		InStock:        raw.Amount > 0,
		Amount:         raw.Amount,
		StatusCode:     line.StatusCode,
		Section:        line.Section,
		Bookcase:       line.Bookcase,
		Shelf:          line.Shelf,
		LastUpdatedUTC: line.LastUpdatedUTC,
	}
}

func resultsSatisfy(results []StoreStockResult, quantity int) bool {
	for _, r := range results {
		if quantity > 0 {
			if r.Amount >= quantity {
				return true
			}
		} else if r.InStock {
			return true
		}
	}
	return false
}

func storeNameFromInfos(infos map[int]jemogfix.RawStoreInfo, num int) string {
	if info, ok := infos[num]; ok {
		return info.Title
	}
	return ""
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
