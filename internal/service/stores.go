package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jesenko/jemogfix-mcp/internal/jemogfix"
	"github.com/jesenko/jemogfix-mcp/internal/parser"
)

func (s *Service) storeDirectory(ctx context.Context) ([]parser.DirectoryStore, error) {
	return cachedValue(s, "stores:directory", s.cfg.StoreTTL, func() ([]parser.DirectoryStore, error) {
		page, err := s.client.Page(ctx, "/butikker-og-aabningstider/")
		if err != nil {
			return nil, err
		}
		stores := parser.ParseStoreDirectory(page)
		if len(stores) == 0 {
			return nil, errors.New("no stores parsed from directory page")
		}
		return stores, nil
	})
}

func (s *Service) resolveStoreNumber(ctx context.Context, slug string) (int, error) {
	slug = strings.Trim(strings.TrimSpace(slug), "/")
	if slug == "" {
		return 0, errors.New("store slug is empty")
	}
	return cachedValue(s, "store:number:"+slug, s.cfg.StoreTTL, func() (int, error) {
		page, err := s.client.Page(ctx, "/butikker-og-aabningstider/"+slug+"/")
		if err != nil {
			return 0, err
		}
		data, ok := parser.FindStateData(page, func(raw json.RawMessage) bool {
			return bytes.Contains(raw, []byte(`"storeAspect4Number"`))
		})
		if !ok {
			return 0, fmt.Errorf("could not find store number on store page %q", slug)
		}
		var st struct {
			StoreAspect4Number int `json:"storeAspect4Number"`
		}
		if err := json.Unmarshal(data, &st); err != nil {
			return 0, fmt.Errorf("decode store page state: %w", err)
		}
		if st.StoreAspect4Number == 0 {
			return 0, fmt.Errorf("store number missing for slug %q", slug)
		}
		return st.StoreAspect4Number, nil
	})
}

func (s *Service) storeInfosByNumber(ctx context.Context, numbers []int) (map[int]jemogfix.RawStoreInfo, error) {
	nums := uniqueSortedInts(numbers)
	if len(nums) == 0 {
		return map[int]jemogfix.RawStoreInfo{}, nil
	}
	key := "store:infos:" + intsKey(nums)
	return cachedValue(s, key, s.cfg.StoreTTL, func() (map[int]jemogfix.RawStoreInfo, error) {
		infos, err := s.client.GetStoreInfos(ctx, nums)
		if err != nil {
			return nil, err
		}
		out := make(map[int]jemogfix.RawStoreInfo, len(infos))
		for _, info := range infos {
			out[info.Aspect4Number] = info
		}
		return out, nil
	})
}

func (s *Service) storeSchedule(ctx context.Context, storeNumber int) (*jemogfix.ScheduleResponse, error) {
	key := fmt.Sprintf("store:schedule:%d", storeNumber)
	return cachedValue(s, key, s.cfg.ScheduleTTL, func() (*jemogfix.ScheduleResponse, error) {
		return s.client.GetStoreSchedule(ctx, storeNumber)
	})
}

// FindStores finds stores by city/postal/name query and/or coordinates.
func (s *Service) FindStores(ctx context.Context, p FindStoresParams) (FindStoresOutput, error) {
	dir, err := s.storeDirectory(ctx)
	if err != nil {
		return FindStoresOutput{}, err
	}
	limit := clampLimit(p.Limit, 5, 25)
	hasCoords := p.Latitude != nil && p.Longitude != nil
	tokens := queryTokens(p.Query)

	type candidate struct {
		store parser.DirectoryStore
		score int
		dist  *float64
	}
	cands := make([]candidate, 0, len(dir))
	for _, st := range dir {
		score := storeMatchScore(st, tokens)
		if len(tokens) > 0 && score == 0 {
			continue
		}
		c := candidate{store: st, score: score}
		if hasCoords {
			d := haversineKm(*p.Latitude, *p.Longitude, st.Latitude, st.Longitude)
			c.dist = &d
		}
		cands = append(cands, c)
	}

	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		switch {
		case hasCoords && a.dist != nil && b.dist != nil && *a.dist != *b.dist:
			return *a.dist < *b.dist
		case len(tokens) > 0 && a.score != b.score:
			return a.score > b.score
		default:
			return a.store.Name < b.store.Name
		}
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}

	results := make([]StoreResult, 0, len(cands))
	for _, c := range cands {
		st := c.store
		res := StoreResult{
			Slug:       st.Slug,
			Name:       st.Name,
			Address:    st.Address,
			ZipCode:    st.ZipCode,
			City:       st.City,
			Phone:      st.Phone,
			Latitude:   st.Latitude,
			Longitude:  st.Longitude,
			DriveIn:    st.DriveIn,
			CityStore:  st.CityStore,
			URL:        strings.TrimRight(s.client.BaseURL(), "/") + st.URL,
			MapURL:     st.MapURL,
			DistanceKm: c.dist,
		}
		if num, err := s.resolveStoreNumber(ctx, st.Slug); err == nil {
			res.StoreNumber = num
			if p.IncludeHours {
				if sched, err := s.storeSchedule(ctx, num); err == nil {
					res.TodayHours, res.IsOpenNow = s.todayStatus(sched)
				}
			}
		}
		results = append(results, res)
	}
	return FindStoresOutput{Stores: results, ObservedAt: s.observedAt()}, nil
}

// GetStoreHours returns regular and special opening hours for a store.
func (s *Service) GetStoreHours(ctx context.Context, p GetStoreHoursParams) (GetStoreHoursOutput, error) {
	ref := strings.TrimSpace(p.Store)
	if ref == "" {
		return GetStoreHoursOutput{}, errors.New("store is required (store number or store slug)")
	}
	var num int
	if n, err := strconv.Atoi(ref); err == nil {
		num = n
	} else {
		n, err := s.resolveStoreNumber(ctx, ref)
		if err != nil {
			return GetStoreHoursOutput{}, err
		}
		num = n
	}
	sched, err := s.storeSchedule(ctx, num)
	if err != nil {
		return GetStoreHoursOutput{}, err
	}
	out := GetStoreHoursOutput{
		StoreNumber: num,
		ObservedAt:  s.observedAt(),
	}
	if infos, err := s.storeInfosByNumber(ctx, []int{num}); err == nil {
		if info, ok := infos[num]; ok {
			out.Name = info.Title
			out.Slug = slugFromStoreURL(info.StoreURL)
		}
	}
	out.General = make([]DayHours, 0, len(sched.GeneralOpeningHours.Schedules))
	for _, d := range sched.GeneralOpeningHours.Schedules {
		day := DayHours{Day: strings.TrimSpace(d.DayHeading), DayEnum: d.DayEnum, Closed: d.IsClosedWholeDay}
		if !d.IsClosedWholeDay {
			day.Opens = formatClock(d.OpeningAt.Hours, d.OpeningAt.Minutes)
			day.Closes = formatClock(d.ClosingAt.Hours, d.ClosingAt.Minutes)
		}
		out.General = append(out.General, day)
	}
	for _, d := range sched.SpecialOpeningHours.Schedules {
		sp := SpecialHours{Label: strings.TrimSpace(d.DayHeading), Closed: d.IsClosedWholeDay}
		if !d.IsClosedWholeDay {
			sp.Opens = formatClock(d.OpeningAt.Hours, d.OpeningAt.Minutes)
			sp.Closes = formatClock(d.ClosingAt.Hours, d.ClosingAt.Minutes)
		}
		out.Special = append(out.Special, sp)
	}
	out.TodayHours, out.IsOpenNow = s.todayStatus(sched)
	return out, nil
}

// StoreBySlug looks up one store by its exact slug from the directory.
func (s *Service) StoreBySlug(ctx context.Context, slug string) (StoreResult, error) {
	slug = strings.Trim(strings.TrimSpace(slug), "/")
	dir, err := s.storeDirectory(ctx)
	if err != nil {
		return StoreResult{}, err
	}
	for _, st := range dir {
		if st.Slug != slug {
			continue
		}
		res := StoreResult{
			Slug:      st.Slug,
			Name:      st.Name,
			Address:   st.Address,
			ZipCode:   st.ZipCode,
			City:      st.City,
			Phone:     st.Phone,
			Latitude:  st.Latitude,
			Longitude: st.Longitude,
			DriveIn:   st.DriveIn,
			CityStore: st.CityStore,
			URL:       strings.TrimRight(s.client.BaseURL(), "/") + st.URL,
			MapURL:    st.MapURL,
		}
		if num, err := s.resolveStoreNumber(ctx, st.Slug); err == nil {
			res.StoreNumber = num
			if sched, err := s.storeSchedule(ctx, num); err == nil {
				res.TodayHours, res.IsOpenNow = s.todayStatus(sched)
			}
		}
		return res, nil
	}
	return StoreResult{}, fmt.Errorf("store %q: %w", slug, jemogfix.ErrNotFound)
}

func (s *Service) todayStatus(sched *jemogfix.ScheduleResponse) (string, *bool) {
	if sched == nil || sched.TodayCalcSchedule == nil {
		return "", nil
	}
	day := sched.TodayCalcSchedule
	if day.IsClosedWholeDay {
		closed := false
		return "Lukket", &closed
	}
	t := s.serverTime(sched)
	openMin := day.OpeningAt.Hours*60 + day.OpeningAt.Minutes
	closeMin := day.ClosingAt.Hours*60 + day.ClosingAt.Minutes
	nowMin := t.Hour()*60 + t.Minute()
	isOpen := nowMin >= openMin && nowMin < closeMin
	hours := formatClock(day.OpeningAt.Hours, day.OpeningAt.Minutes) + "-" + formatClock(day.ClosingAt.Hours, day.ClosingAt.Minutes)
	return hours, &isOpen
}

func (s *Service) serverTime(sched *jemogfix.ScheduleResponse) time.Time {
	if raw := strings.TrimSpace(sched.ServerTime); raw != "" {
		if t, err := time.ParseInLocation("02.01.2006 15.04.05", raw, s.loc); err == nil {
			return t
		}
	}
	return s.now().In(s.loc)
}

func formatClock(h, m int) string {
	return fmt.Sprintf("%02d:%02d", h, m)
}

func slugFromStoreURL(storeURL string) string {
	u, err := url.Parse(storeURL)
	if err != nil {
		return ""
	}
	path := strings.Trim(u.Path, "/")
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	return parts[len(parts)-1]
}

func uniqueSortedInts(in []int) []int {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, n := range in {
		if n == 0 || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func intsKey(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

func normalizeText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"æ", "ae", "ø", "o", "å", "aa",
		"ä", "ae", "ö", "oe", "ü", "ue", "é", "e",
	)
	return replacer.Replace(s)
}

func queryTokens(q string) []string {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	fields := strings.FieldsFunc(q, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n'
	})
	if len(fields) == 0 {
		return nil
	}
	tokens := make([]string, 0, len(fields))
	for _, f := range fields {
		if n := normalizeText(f); n != "" {
			tokens = append(tokens, n)
		}
	}
	return tokens
}

func storeMatchScore(st parser.DirectoryStore, tokens []string) int {
	if len(tokens) == 0 {
		return 1
	}
	fields := map[string]string{
		"name":    normalizeText(st.Name),
		"city":    normalizeText(st.City),
		"zip":     normalizeText(st.ZipCode),
		"address": normalizeText(st.Address),
		"slug":    normalizeText(st.Slug),
	}
	total := 0
	for _, token := range tokens {
		best := 0
		for field, val := range fields {
			if val == token {
				switch field {
				case "zip", "city", "slug", "name":
					if best < 100 {
						best = 100
					}
				default:
					if best < 60 {
						best = 60
					}
				}
				continue
			}
			if strings.Contains(val, token) {
				switch field {
				case "name", "city", "slug":
					if best < 50 {
						best = 50
					}
				default:
					if best < 30 {
						best = 30
					}
				}
			}
		}
		if best == 0 {
			return 0
		}
		total += best
	}
	return total
}

func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0
	toRad := func(deg float64) float64 { return deg * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}
