package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/bedag/storagegrid-sdk-go/models"
)

// pagingGrid pages /grid/accounts like StorageGrid: 25 tenants without a limit, sorted by ID,
// starting after the exclusive marker. ignoreMarker makes it serve the first page every time.
type pagingGrid struct {
	ids          []string
	ignoreMarker bool
	requests     int
}

func (g *pagingGrid) DoParsed(_ context.Context, _, path string, _, output interface{}) error {
	g.requests++
	u, err := url.Parse(path)
	if err != nil {
		return err
	}
	limit := 25
	if l := u.Query().Get("limit"); l != "" {
		limit, _ = strconv.Atoi(l)
	}
	start := 0
	if m := u.Query().Get("marker"); m != "" && !g.ignoreMarker {
		start = sort.SearchStrings(g.ids, m) + 1
	}
	page := []models.Tenant{}
	for i := start; i < len(g.ids) && len(page) < limit; i++ {
		page = append(page, models.Tenant{Id: g.ids[i]})
	}
	body, _ := json.Marshal(map[string]interface{}{"data": page})
	return json.Unmarshal(body, output)
}

func (g *pagingGrid) DoUnparsed(context.Context, string, string, interface{}) (*http.Response, error) {
	return nil, nil
}

func tenantIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("%020d", i+1)
	}
	return ids
}

func TestListReturnsTenantsPastTheFirstPage(t *testing.T) {
	for _, n := range []int{0, 1, 165, tenantPageSize, 2 * tenantPageSize} {
		grid := &pagingGrid{ids: tenantIDs(n)}
		got, err := NewTenantService(grid).List(context.Background())
		if err != nil {
			t.Fatalf("%d tenants: %v", n, err)
		}
		var gotIDs []string
		for _, tenant := range *got {
			gotIDs = append(gotIDs, tenant.Id)
		}
		if strings.Join(gotIDs, ",") != strings.Join(grid.ids, ",") {
			t.Fatalf("%d tenants: got %d tenants, want every tenant once in order", n, len(gotIDs))
		}
	}
}

func TestListFailsWhenTheGridIgnoresTheMarker(t *testing.T) {
	grid := &pagingGrid{ids: tenantIDs(165), ignoreMarker: true}
	if _, err := NewTenantService(grid).List(context.Background()); err == nil {
		t.Fatal("expected an error instead of listing the first page forever")
	}
	if grid.requests != 2 {
		t.Fatalf("requests = %d, want 2", grid.requests)
	}
}
