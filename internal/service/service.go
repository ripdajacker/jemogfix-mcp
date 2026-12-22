package service

import (
	"fmt"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/jesenko/jemogfix-mcp/internal/cache"
	"github.com/jesenko/jemogfix-mcp/internal/config"
	"github.com/jesenko/jemogfix-mcp/internal/httpclient"
	"github.com/jesenko/jemogfix-mcp/internal/jemogfix"
	"github.com/jesenko/jemogfix-mcp/internal/parser"
)

// Service orchestrates caching, API calls and normalization.
type Service struct {
	cfg    config.Config
	client *jemogfix.Client
	cache  *cache.Cache
	sf     singleflight.Group
	loc    *time.Location
	now    func() time.Time
}

// New wires up the service with default dependencies.
func New(cfg config.Config) *Service {
	h := httpclient.New(cfg)
	loc, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		loc = time.UTC
	}
	return &Service{
		cfg:    cfg,
		client: jemogfix.NewClient(h, cfg.Language),
		cache:  cache.New(),
		loc:    loc,
		now:    time.Now,
	}
}

// BaseURL returns the configured site base URL.
func (s *Service) BaseURL() string { return s.client.BaseURL() }

func (s *Service) observedAt() string {
	return s.now().UTC().Format(time.RFC3339)
}

func cachedValue[T any](s *Service, key string, ttl time.Duration, fn func() (T, error)) (T, error) {
	var zero T
	if v, ok := s.cache.Get(key); ok {
		if typed, ok := v.(T); ok {
			return typed, nil
		}
	}
	v, err, _ := s.sf.Do(key, func() (any, error) {
		if cached, ok := s.cache.Get(key); ok {
			if typed, ok := cached.(T); ok {
				return typed, nil
			}
		}
		val, err := fn()
		if err != nil {
			return nil, err
		}
		s.cache.Set(key, val, ttl)
		return val, nil
	})
	if err != nil {
		return zero, err
	}
	typed, ok := v.(T)
	if !ok {
		return zero, fmt.Errorf("cache type mismatch for key %s", key)
	}
	return typed, nil
}

func parseSort(sort string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case "", "relevance", "1", "bedste match":
		return 1, nil
	case "price_asc", "price-asc", "2":
		return 2, nil
	case "price_desc", "price-desc", "3":
		return 3, nil
	case "name_asc", "name-asc", "4":
		return 4, nil
	case "name_desc", "name-desc", "5":
		return 5, nil
	default:
		return 0, fmt.Errorf("invalid sort %q: use relevance, price_asc, price_desc, name_asc or name_desc", sort)
	}
}

func effectiveStore(param, configured int) int {
	if param > 0 {
		return param
	}
	return configured
}

func buildCategoryTree(cats []parser.Category, baseURL string) []CategoryNode {
	byID := make(map[string]parser.Category, len(cats))
	children := make(map[string][]string)
	var roots []string
	for _, c := range cats {
		byID[c.ID] = c
	}
	for _, c := range cats {
		parentID := ""
		if len(c.ID) > 2 {
			parentID = c.ID[:len(c.ID)-2]
		}
		if parentID != "" {
			if _, ok := byID[parentID]; ok {
				children[parentID] = append(children[parentID], c.ID)
				continue
			}
		}
		roots = append(roots, c.ID)
	}
	var build func(id string) CategoryNode
	build = func(id string) CategoryNode {
		c := byID[id]
		node := CategoryNode{
			ID:   c.ID,
			Slug: c.Slug,
			Name: c.Name,
			URL:  strings.TrimRight(baseURL, "/") + "/" + c.Slug + "/" + c.ID + "/",
		}
		for _, childID := range children[id] {
			node.Children = append(node.Children, build(childID))
		}
		return node
	}
	out := make([]CategoryNode, 0, len(roots))
	for _, id := range roots {
		out = append(out, build(id))
	}
	return out
}

// TrimCategories limits the depth of the category tree. depth <= 0 means no
// limit.
func TrimCategories(nodes []CategoryNode, depth int) []CategoryNode {
	if depth <= 0 {
		return nodes
	}
	out := make([]CategoryNode, 0, len(nodes))
	for _, n := range nodes {
		copied := n
		if depth == 1 {
			copied.Children = nil
		} else {
			copied.Children = TrimCategories(n.Children, depth-1)
		}
		out = append(out, copied)
	}
	return out
}

// FindSubtree returns the subtree rooted at category id (or the whole tree if
// id is empty).
func FindSubtree(nodes []CategoryNode, id string) ([]CategoryNode, bool) {
	if id == "" {
		return nodes, true
	}
	for _, n := range nodes {
		if n.ID == id {
			return []CategoryNode{n}, true
		}
		if sub, ok := FindSubtree(n.Children, id); ok {
			return sub, true
		}
	}
	return nil, false
}

// CountCategories counts all category nodes in the tree.
func CountCategories(nodes []CategoryNode) int {
	total := 0
	for _, n := range nodes {
		total += 1 + CountCategories(n.Children)
	}
	return total
}
